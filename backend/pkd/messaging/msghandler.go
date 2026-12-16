/*
  - Copyright 2022 Sven Loesekann
    Licensed under the Apache License, Version 2.0 (the "License");
    you may not use this file except in compliance with the License.
    You may obtain a copy of the License at
    http://www.apache.org/licenses/LICENSE-2.0
    Unless required by applicable law or agreed to in writing, software
    distributed under the License is distributed on an "AS IS" BASIS,
    WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
    See the License for the specific language governing permissions and
    limitations under the License.
*/
package messaging

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"math/rand"
	"os"
	"react-and-go/pkd/gasstation"
	"strconv"
	"strings"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

const (
	connectTimeout       = 5 * time.Second
	connectWaitTimeout   = connectTimeout + 5*time.Second
	maxReconnectInterval = 5 * time.Second
	keepAlive            = 5 * time.Second
	pingTimeout          = 2 * time.Second
	publishTimeout       = 5 * time.Second
	maxPriceMilli        = 10000
	maxFutureTimeSkew    = 24 * time.Hour
	gasPriceTopicEnv     = "MSG_GAS_PRICE_TOPIC"
)

type PriceUpdates struct {
	Useconds     int64
	Diesel       json.Number
	E5           json.Number
	E10          json.Number
	Diesel_delta float64
	E5_delta     float64
	E10_delta    float64
}

var (
	clientMu    sync.RWMutex
	lifecycleMu sync.Mutex
	client      mqtt.Client
)

var gasPriceMsgHandler mqtt.MessageHandler = func(client mqtt.Client, msg mqtt.Message) {
	//fmt.Printf("Message: %s received on topic: %s size: %d\n", msg.Payload(), msg.Topic(), len(msg.Payload()))
	startTime := time.Now()
	log.Printf("Message received on topic: %s size: %d\n", msg.Topic(), len(msg.Payload()))
	ptr := msg.Payload()
	HandlePriceUpdate(&ptr, msg.Topic())
	log.Printf("Message processed in: %v on topic: %s size: %d\n", time.Since(startTime), msg.Topic(), len(msg.Payload()))
}

var messagePubHandler mqtt.MessageHandler = func(client mqtt.Client, msg mqtt.Message) {
	log.Printf("Message received on topic %s size: %d\n", msg.Topic(), len(msg.Payload()))
}

var connectHandler mqtt.OnConnectHandler = func(client mqtt.Client) {
	log.Println("Connected")
	subscribeToTopic(client, os.Getenv(gasPriceTopicEnv))
}

var connectionLostHandler mqtt.ConnectionLostHandler = func(client mqtt.Client, err error) {
	log.Printf("Connection Lost: %v. Automatic reconnect enabled.\n", err)
}

func getClient() mqtt.Client {
	clientMu.RLock()
	defer clientMu.RUnlock()
	return client
}

func Start() {
	lifecycleMu.Lock()
	defer lifecycleMu.Unlock()

	msgServerUrl := strings.TrimSpace(os.Getenv("MSG_PARAMS"))
	msgClientId := strings.TrimSpace(os.Getenv("MSG_CLIENT_ID"))
	msgServerUser := os.Getenv("MSG_SERVER_USER")
	msgServerPwd := os.Getenv("MSG_SERVER_PWD")
	if len(msgServerUrl) == 0 {
		log.Printf("MQTT broker URL (%s) is not configured\n", "MSG_PARAMS")
		return
	}
	options := mqtt.NewClientOptions()
	options.AddBroker(msgServerUrl)
	options.SetClientID(msgClientId)
	options.SetUsername(msgServerUser)
	options.SetPassword(msgServerPwd)
	options.SetDefaultPublishHandler(messagePubHandler)
	options.SetOnConnectHandler(connectHandler)
	options.SetConnectionLostHandler(connectionLostHandler)
	options.SetAutoReconnect(true)
	options.SetMaxReconnectInterval(maxReconnectInterval)
	options.SetConnectTimeout(connectTimeout)
	options.SetKeepAlive(keepAlive)
	options.SetPingTimeout(pingTimeout)

	newClient := mqtt.NewClient(options)
	clientMu.Lock()
	oldClient := client
	client = newClient
	clientMu.Unlock()
	if oldClient != nil {
		oldClient.Disconnect(0)
	}
	connectClient(newClient)
	log.Printf("MQTT client configured for: %v id: %v\n", msgServerUrl, msgClientId)
}

func connectClient(c mqtt.Client) {
	token := c.Connect()
	if !token.WaitTimeout(connectWaitTimeout) {
		log.Printf("Connection attempt timed out after %v\n", connectWaitTimeout)
		return
	}
	if err := token.Error(); err != nil {
		log.Printf("Connection failed: %v\n", err)
	} else {
		log.Printf("Connected to MQTT broker\n")
	}
}

func Stop() {
	lifecycleMu.Lock()
	defer lifecycleMu.Unlock()

	clientMu.Lock()
	c := client
	client = nil
	clientMu.Unlock()
	if c != nil {
		c.Disconnect(1000)
	}
}

func SendMsg(msg string) error {
	c := getClient()
	if c == nil {
		return fmt.Errorf("mqtt client is not initialized")
	}
	if !c.IsConnected() || !c.IsConnectionOpen() {
		return fmt.Errorf("mqtt client is not connected")
	}
	msgGasPriceTopic := strings.TrimSpace(os.Getenv(gasPriceTopicEnv))
	if len(msgGasPriceTopic) == 0 {
		return fmt.Errorf("mqtt topic is not configured")
	}
	token := c.Publish(msgGasPriceTopic, 0, false, msg)
	if !token.WaitTimeout(publishTimeout) {
		return fmt.Errorf("mqtt publish timed out")
	}
	if err := token.Error(); err != nil {
		return fmt.Errorf("mqtt publish failed: %w", err)
	}
	return nil
}

func ConnectionCheck() {
	lifecycleMu.Lock()
	defer lifecycleMu.Unlock()

	c := getClient()
	if c == nil {
		return
	}
	if c.IsConnected() {
		return
	}
	log.Printf("MQTT connection lost, trying to reconnect\n")
	connectClient(c)
}

func parsePriceUpdatePayload(msgArr *[]byte) ([]gasstation.GasStationPrices, error) {
	var priceUpdateRawMap map[string]json.RawMessage
	if err := json.Unmarshal(*msgArr, &priceUpdateRawMap); err != nil {
		return nil, fmt.Errorf("unmarshal failed: %w", err)
	}
	var myGasStationPrices []gasstation.GasStationPrices
	for key, value := range priceUpdateRawMap {
		myPriceUpdates := PriceUpdates{Useconds: 0, Diesel: "0", E5: "0", E10: "0", Diesel_delta: 0, E5_delta: 0, E10_delta: 0}
		if err := json.Unmarshal(value, &myPriceUpdates); err != nil {
			log.Printf("Skipping station %v: unmarshal failed: %v\n", key, err)
			continue
		}
		if err := validatePriceUpdateTimestamp(myPriceUpdates.Useconds); err != nil {
			log.Printf("Skipping station %v: %v\n", key, err)
			continue
		}
		diesel, err := parsePriceUpdateValue(myPriceUpdates.Diesel)
		if err != nil {
			log.Printf("Skipping station %v: diesel %v\n", key, err)
			continue
		}
		e5, err := parsePriceUpdateValue(myPriceUpdates.E5)
		if err != nil {
			log.Printf("Skipping station %v: e5 %v\n", key, err)
			continue
		}
		e10, err := parsePriceUpdateValue(myPriceUpdates.E10)
		if err != nil {
			log.Printf("Skipping station %v: e10 %v\n", key, err)
			continue
		}
		myGasStationPrices = append(myGasStationPrices, gasstation.GasStationPrices{
			GasStationID: key,
			E5:           e5,
			E10:          e10,
			Diesel:       diesel,
			Timestamp:    time.Unix(myPriceUpdates.Useconds, 0),
		})
	}
	return myGasStationPrices, nil
}

func validatePriceUpdateTimestamp(useconds int64) error {
	if useconds <= 0 {
		return fmt.Errorf("invalid timestamp: %d", useconds)
	}
	if time.Unix(useconds, 0).After(time.Now().Add(maxFutureTimeSkew)) {
		return fmt.Errorf("timestamp is in the future: %d", useconds)
	}
	return nil
}

func parsePriceUpdateValue(value json.Number) (int, error) {
	rawValue := strings.TrimSpace(string(value))
	if len(rawValue) == 0 {
		return 0, fmt.Errorf("empty price")
	}
	rawValue = strings.ReplaceAll(rawValue, ",", ".")
	parsedValue, err := strconv.ParseFloat(rawValue, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid price %q: %w", string(value), err)
	}
	if math.IsNaN(parsedValue) || math.IsInf(parsedValue, 0) {
		return 0, fmt.Errorf("invalid price %q", string(value))
	}
	if parsedValue < 0 {
		return 0, fmt.Errorf("negative price %q", string(value))
	}
	scaledValue := math.Round(parsedValue * 1000)
	if scaledValue > maxPriceMilli {
		return 0, fmt.Errorf("price %q is out of range", string(value))
	}
	return int(scaledValue), nil
}

func HandlePriceUpdate(msgArr *[]byte, topicName string) {
	myGasStationPrices, err := parsePriceUpdatePayload(msgArr)
	if err != nil {
		log.Printf("Price update on topic: %s size: %d could not be parsed: %v\n", topicName, len(*msgArr), err)
		return
	}
	if len(myGasStationPrices) == 0 {
		log.Printf("Price update on topic: %s contained no valid price updates\n", topicName)
		return
	}
	if len(strings.TrimSpace(os.Getenv("MSG_MESSAGES"))) > 3 {
		for index := range myGasStationPrices {
			myGasStationPrices[index] = scramblePrices(myGasStationPrices[index])
		}
	}
	//log.Printf("GasStationPrices: %v", myGasStationPrices)
	log.Printf("Priceupdates received: %v", len(myGasStationPrices))
	gasstation.UpdatePrice(&myGasStationPrices)
}

func subscribeToTopic(c mqtt.Client, topicName string) {
	topicName = strings.TrimSpace(topicName)
	if len(topicName) == 0 {
		log.Printf("MQTT topic (%v) is not configured\n", gasPriceTopicEnv)
		return
	}
	token := c.Subscribe(topicName, 1, gasPriceMsgHandler)
	if !token.WaitTimeout(connectTimeout) {
		log.Printf("Topic subscription to topic: %v timed out", topicName)
		return
	}
	if err := token.Error(); err != nil {
		log.Printf("Topic subscription to topic: %v failed: %v", topicName, err)
	} else {
		log.Printf("Subscribed to topic %s\n", topicName)
	}
}

// to have new test prices every time
func scramblePrices(myGasStationPrices gasstation.GasStationPrices) gasstation.GasStationPrices {
	scrambleValue := rand.Intn(20) - 10
	//log.Printf("ScrambleValue: %v", scrambleValue)
	myGasStationPrices.E10 = myGasStationPrices.E10 + scrambleValue
	myGasStationPrices.E5 = myGasStationPrices.E5 + scrambleValue
	myGasStationPrices.Diesel = myGasStationPrices.Diesel + scrambleValue
	return myGasStationPrices
}
