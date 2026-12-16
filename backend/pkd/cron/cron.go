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
package cron

import (
	"fmt"
	"log"
	"os"
	gsclient "react-and-go/pkd/controller/client"
	"react-and-go/pkd/gasstation"
	"react-and-go/pkd/messaging"
	"strings"
	"time"

	"github.com/go-co-op/gocron/v2"
)

type CircleCenter struct {
	Latitude  float64
	Longitude float64
}

var HamburgAndSH = [...]CircleCenter{
	{
		Latitude:  54.824158,
		Longitude: 8.346131,
	},
	{
		Latitude:  54.715297,
		Longitude: 8.775641,
	},
	{
		Latitude:  54.661861,
		Longitude: 9.180214,
	},
	{
		Latitude:  54.677340,
		Longitude: 9.743868,
	},
	{
		Latitude:  54.298884,
		Longitude: 8.743990,
	},
	{
		Latitude:  54.308298,
		Longitude: 9.317139,
	},
	{
		Latitude:  54.306721,
		Longitude: 9.792173,
	},
	{
		Latitude:  54.280894,
		Longitude: 10.247840,
	},
	{
		Latitude:  54.333907,
		Longitude: 10.987011,
	},
	{
		Latitude:  54.019711,
		Longitude: 10.643870,
	},
	{
		Latitude:  53.889138,
		Longitude: 10.020025,
	},
	{
		Latitude:  53.913517,
		Longitude: 9.572239,
	},
	{
		Latitude:  53.928135,
		Longitude: 9.042212,
	},
	{
		Latitude:  53.648308,
		Longitude: 10.580193,
	},
	{
		Latitude:  53.473590,
		Longitude: 10.277897,
	},
	{
		Latitude:  53.522599,
		Longitude: 9.800100,
	},
}

var requestCounter int64 = 0
var apikeyIndex = 0
var scheduler gocron.Scheduler

func Start() {
	/*
		var apikeys [3]string
		for index, _ := range apikeys {
			apikeys[index] = os.Getenv(fmt.Sprintf("APIKEY%v", index+1))
		}
	*/

	//gasstation.CalcCountyTimeSlots()
	//gsclient.UpdateGasStations(nil)

	var err error
	scheduler, err = gocron.NewScheduler(gocron.WithLocation(time.UTC))
	if err != nil {
		log.Fatalf("Scheduler not created: %v", err)
	}

	_, err = scheduler.NewJob(
		gocron.DailyJob(1, gocron.NewAtTimes(gocron.NewAtTime(1, 7, 0))),
		gocron.NewTask(func() {
			if err := gsclient.UpdateGasStations(); err != nil {
				log.Printf("Gas station update failed: %v\n", err)
			}
		}),
	)
	if err != nil {
		log.Fatalf("Job not created: %v", err)
	}

	_, err = scheduler.NewJob(
		gocron.DurationJob(60*time.Second),
		gocron.NewTask(messaging.ConnectionCheck),
		gocron.WithTags("messaging"),
	)
	if err != nil {
		log.Fatalf("Job not created: %v", err)
	}

	_, err = scheduler.NewJob(
		gocron.DailyJob(1, gocron.NewAtTimes(gocron.NewAtTime(0, 2, 0))),
		gocron.NewTask(func() {
			if err := gasstation.CalcCountyTimeSlots(); err != nil {
				log.Printf("CalcCountyTimeSlots failed: %v\n", err)
			}
		}),
		gocron.WithTags("timeslices"),
	)
	if err != nil {
		log.Fatalf("Job not created: %v", err)
	}

	_, err = scheduler.NewJob(
		gocron.DailyJob(1, gocron.NewAtTimes(gocron.NewAtTime(2, 5, 0))),
		gocron.NewTask(func() {
			if err := gasstation.ReCalcCountyStatePrices(); err != nil {
				log.Printf("ReCalcCountyStatePrices failed: %v\n", err)
			}
		}),
		gocron.WithTags("averages"),
	)
	if err != nil {
		log.Fatalf("Job not created: %v", err)
	}

	_, err = scheduler.NewJob(
		gocron.DailyJob(1, gocron.NewAtTimes(gocron.NewAtTime(3, 8, 0))),
		gocron.NewTask(func() {
			if err := gasstation.CleanupOldPrices(); err != nil {
				log.Printf("CleanupOldPrices failed: %v\n", err)
			}
		}),
		gocron.WithTags("cleanupOldPrices"),
	)
	if err != nil {
		log.Fatalf("Job not created: %v", err)
	}

	msgFileStr := os.Getenv("MSG_MESSAGES")
	if len(strings.TrimSpace(msgFileStr)) > 3 {
		msgFiles := strings.Split(msgFileStr, ";")
		_, err = scheduler.NewJob(
			gocron.DurationJob(60*time.Second),
			gocron.NewTask(sendTestPriceMsgs, msgFiles),
			gocron.WithTags("prices"),
		)
		if err != nil {
			log.Fatalf("Job not created: %v", err)
		}
	}
	scheduler.Start()
}

func Stop() {
	if scheduler != nil {
		if err := scheduler.Shutdown(); err != nil {
			log.Printf("Scheduler shutdown failed: %v\n", err)
		}
	}
}

func sendTestPriceMsgs(msgFiles []string) {
	for _, value := range msgFiles {
		jsonFile, err := os.ReadFile(fmt.Sprintf("msg-examples/%v", value))
		if err != nil {
			log.Printf("file not found: %v\n", value)
			return
		}
		if err := messaging.SendMsg(string(jsonFile)); err != nil {
			log.Printf("Sending message failed: %v\n", err)
		}
		//log.Printf("Msg send: %v", string(jsonFile))
		time.Sleep(10 * time.Second)
	}
}

func updatePriceRegion(regionCircleCenters [16]CircleCenter, apikeys [3]string) {
	for index, value := range HamburgAndSH {
		//time.Sleep(6 * time.Second)
		time.Sleep(15 * time.Second)
		log.Printf("index: %v value: %v", index, value)
		/*
			err := gsclient.UpdateGsPrices(value.Latitude, value.Longitude, 25.0, apikeys[apikeyIndex])
			if err != nil {
				log.Printf("Region Canceled index: %v\n", index)
				updateApiKeyIndex()
				break
			}
		*/
		requestCounter += 1
		if requestCounter%45 == 0 {
			updateApiKeyIndex()
		}
		log.Printf("Request %v, ApikeyIndex: %v\n", requestCounter, apikeyIndex)
	}
}

func updateApiKeyIndex() {
	if apikeyIndex < 2 {
		apikeyIndex += 1
	} else {
		apikeyIndex = 0
	}
}
