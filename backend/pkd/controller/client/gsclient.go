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
package gsclient

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"react-and-go/pkd/gasstation"
	"strconv"
	"strings"
	"time"
)

type gsResponse struct {
	Ok       bool         `json:"ok"`
	License  string       `json:"license"`
	Data     string       `json:"data"`
	Status   string       `json:"status"`
	Stations []gsStations `json:"stations"`
}

type gsStations struct {
	Id          string  `json:"id"`
	Name        string  `json:"name"`
	Brand       string  `json:"brand"`
	Street      string  `json:"street"`
	Place       string  `json:"place"`
	Lat         float64 `json:"lat"`
	Lng         float64 `json:"lng"`
	Dist        float64 `json:"dist"`
	Diesel      float64 `json:"diesel"`
	E5          float64 `json:"e5"`
	E10         float64 `json:"e10"`
	IsOpen      bool    `json:"isOpen"`
	HouseNumber string  `json:"houseNumber"`
	PostCode    int     `json:"postCode"`
}

func UpdateGasStations() error {
	year := time.Now().AddDate(0, 0, -2).Year()
	month := time.Now().AddDate(0, 0, -2).Month()
	day := time.Now().AddDate(0, 0, -2).Day()
	token := os.Getenv("GITEA_TOKEN")
	url := fmt.Sprintf("https://data.tankerkoenig.de/tankerkoenig-organization/tankerkoenig-data/raw/branch/master/stations/%04d/%02d/%04d-%02d-%02d-stations.csv?token=%s", year, month, year, month, day, token)
	/*
		url := fmt.Sprintf("https://dev.azure.com/tankerkoenig/362e70d1-bafa-4cf7-a346-1f3613304973/_apis/git/repositories/0d6e7286-91e4-402c-af56-fa75be1f223d/Items?path=/stations/%04d/%02d/%04d-%02d-%02d-stations.csv"+
			"&recursionLevel=0&includeContentMetadata=true&versionDescriptor.version=master&versionDescriptor.versionOptions=0&versionDescriptor.versionType=0&includeContent=true&resolveLfs=true", year, month, year, month, day)
	*/
	client := http.Client{
		Timeout: 2 * time.Minute,
	}
	response, err := client.Get(url)
	if err != nil {
		log.Printf("Gas station request failed: %v\n", err)
		return fmt.Errorf("gas station request failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		log.Printf("Request failed with status: %v\n", response.Status)
		return fmt.Errorf("gas station request failed with status: %v", response.Status)
	}
	reader := csv.NewReader(response.Body)
	rows, err := reader.ReadAll()
	if err != nil {
		log.Printf("Cannot read request body: %v\n", err)
		return fmt.Errorf("cannot read gas station response: %w", err)
	}
	gasStationImports, err := convertCsvToGasStationImports(&rows)
	if err != nil {
		log.Printf("Cannot parse gas station import: %v\n", err)
		return fmt.Errorf("cannot parse gas station import: %w", err)
	}
	log.Printf("Result: %v\n", len(gasStationImports))
	//log.Default().Fatalf("Result: GasStationImport {\nUuid: %v\nStationName: %v\nBrand: %v\nStreet: %v\nHouseNumber: %v\nPostCode: %v\nCity: %v\nLatitude: %v\nLongitude: %v\nFirstActive: %v\nOpeningTimesJson: %v\n",
	//	gasStationImports[0].Uuid, gasStationImports[0].StationName, gasStationImports[0].Brand, gasStationImports[0].Street, gasStationImports[0].HouseNumber, gasStationImports[0].PostCode, gasStationImports[0].City,
	//	gasStationImports[0].Latitude, gasStationImports[0].Longitude, gasStationImports[0].FirstActive, gasStationImports[0].OpeningTimesJson)
	return gasstation.UpdateGasStations(&gasStationImports)
}

func convertCsvToGasStationImports(rows *[][]string) ([]gasstation.GasStationImport, error) {
	var result []gasstation.GasStationImport
	for rowIndex, row := range *rows {
		//ignore header
		if len(row) > 0 && strings.ToLower(strings.TrimSpace(row[0])) == "uuid" {
			continue
		}
		if len(row) < 11 {
			return nil, fmt.Errorf("row %d has %d columns, expected at least 11", rowIndex, len(row))
		}
		lat, err := strconv.ParseFloat(strings.TrimSpace(row[7]), 64)
		if err != nil {
			return nil, fmt.Errorf("row %d has an invalid latitude: %w", rowIndex, err)
		}
		lng, err := strconv.ParseFloat(strings.TrimSpace(row[8]), 64)
		if err != nil {
			return nil, fmt.Errorf("row %d has an invalid longitude: %w", rowIndex, err)
		}
		//log.Default().Printf("Date: %v", strings.TrimSpace(row[9]))
		firstActive, err := time.Parse("2006-01-02 15:04:05-07", strings.TrimSpace(row[9]))
		if err != nil {
			return nil, fmt.Errorf("row %d has an invalid firstActive date: %w", rowIndex, err)
		}
		//log.Default().Printf("GoDate: %v", firstActive.UTC())
		gsImport := gasstation.GasStationImport{Uuid: strings.TrimSpace(row[0]),
			StationName:      strings.TrimSpace(row[1]),
			Brand:            strings.TrimSpace(row[2]),
			Street:           strings.TrimSpace(row[3]),
			HouseNumber:      strings.TrimSpace(row[4]),
			PostCode:         strings.TrimSpace(row[5]),
			City:             strings.TrimSpace(row[6]),
			Latitude:         lat,
			Longitude:        lng,
			FirstActive:      firstActive,
			OpeningTimesJson: strings.TrimSpace(row[10]),
		}
		result = append(result, gsImport)
	}
	return result, nil
}

func UpdateGsPrices1() error {
	var latitude = 52.521
	var longitude = 13.438
	var radiusKM = 10.0
	apikey := os.Getenv("APIKEY1")
	return UpdateGsPrices(latitude, longitude, radiusKM, apikey)
}

func UpdateGsPrices(latitude float64, longitude float64, radiusKM float64, apikey string) error {
	log.Printf("Price requested Latitude: %f Longitude: %f radiusKM:: %f\n", latitude, longitude, radiusKM)
	var queryUrl = fmt.Sprintf("https://creativecommons.tankerkoenig.de/json/list.php?lat=%f&lng=%f&rad=%f&sort=dist&type=all&apikey=%v", latitude, longitude, radiusKM, strings.TrimSpace(apikey))
	//log.Printf("Url: %v", queryUrl)
	client := http.Client{
		Timeout: 5 * time.Second,
	}
	response, err := client.Get(queryUrl)
	if err != nil {
		log.Printf("Request failed: %v\n", err.Error())
		return err
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 {
		log.Printf("Response status: %v\n", response.Status)
		err := fmt.Errorf("response status: %v", response.Status)
		return err
	}
	var myGsResponse gsResponse
	if err := json.NewDecoder(response.Body).Decode(&myGsResponse); err != nil {
		log.Printf("Json decode failed: %v\n", err.Error())
		return err
	}
	stationPricesMap := make(map[string]gasstation.GasStationPrices)
	for _, value := range myGsResponse.Stations {
		stationPricesMap[value.Id] = gasstation.GasStationPrices{GasStationID: value.Id, E5: int(value.E5 * 1000), E10: int(value.E10 * 1000), Diesel: int(value.Diesel * 1000), Timestamp: time.Now()}
	}
	var gasPriceUpdates []gasstation.GasStationPrices
	for _, value := range stationPricesMap {
		gasPriceUpdates = append(gasPriceUpdates, value)
	}
	log.Printf("Number of Price updates: %v\n", len(gasPriceUpdates))
	gasstation.UpdatePrice(&gasPriceUpdates)
	/*
		body, err := ioutil.ReadAll(response.Body)
		if err != nil {
			log.Fatalf("Read body failed: %v\n", body)
		}
		//fmt.Printf("Body received: %v", string(body))
		err1 := json.Unmarshal(body, &myGsResponse)
		if err1 != nil {
			log.Fatalf("Error: %v\n", err1.Error())
		}
	*/
	/*
		result, _ := json.Marshal(myGsResponse)
		log.Printf("Json: %v\n", string(result))
	*/
	return nil
}
