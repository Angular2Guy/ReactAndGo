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
package aufile

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"react-and-go/pkd/gasstation"
	"react-and-go/pkd/gasstation/gsmodel"
	"react-and-go/pkd/postcode"
	"react-and-go/pkd/postcode/pcmodel"
	"strings"
)

type coordinateTuple [2]float64

type coordinateList []coordinateTuple

type plzPolygon struct {
	Typestr     string `json:"type"`
	Coordinates []coordinateList
}

type plzProperties struct {
	Plz        int32   `json:"plz,string"`
	Label      string  `json:"note"`
	Population int32   `json:"einwohner"`
	SquareKM   float32 `json:"qkm"`
}

type plzContainer struct {
	Typestr    string        `json:"type"`
	Properties plzProperties `json:"properties"`
	Geometry   plzPolygon    `json:"geometry"`
}

func UpdatePostCodeCoordinates(fileName string) error {
	gzReader, file, err := createReader(fileName)
	if err != nil {
		return err
	}
	defer gzReader.Close()
	defer file.Close()

	jsonDecoder := json.NewDecoder(gzReader)
	plzContainerNumber := 0
	result := []postcode.PostCodeData{}

	if _, err := jsonDecoder.Token(); err != nil {
		log.Printf("Failed to read json token: %v", err)
		return err
	}
	for jsonDecoder.More() {
		myPlzContainer := plzContainer{}
		if err := jsonDecoder.Decode(&myPlzContainer); err != nil {
			log.Printf("Failed to decode postcode: %v", err)
			return err
		}
		plzContainerNumber++
		myPostCode := createPostCode(&myPlzContainer)
		result = append(result, myPostCode)
		//log.Printf("PostCode: %v\n", myPostCode)
	}
	if _, err := jsonDecoder.Token(); err != nil {
		log.Printf("Failed to read json token: %v", err)
		return err
	}
	//log.Printf("Number of postcodes: %v\n", plzContainerNumber)
	return postcode.ImportPostCodeData(result)
}

func UpdateStatesAndCounties(fileName string) error {
	gzReader, file, err := createReader(fileName)
	if err != nil {
		return err
	}

	defer gzReader.Close()
	defer file.Close()

	stateToAmount := make(map[string]int)
	plzToState := make(map[string]string)
	plzToCounty := make(map[string]string)
	var plzs []string
	lineId := 0
	scanner := bufio.NewScanner(gzReader)
	for scanner.Scan() {
		line := scanner.Text()
		lineTokens := strings.Split(line, ",")
		if lineId == 0 || len(lineTokens) < 6 {
			lineId += 1
			continue
		}
		//log.Printf(line)
		if len(strings.TrimSpace(lineTokens[4])) > 1 {
			plzToCounty[lineTokens[3]] = lineTokens[4]
		} else {
			plzToCounty[lineTokens[3]] = "Kreisfrei"
		}
		plzToState[lineTokens[3]] = lineTokens[5]
		plzs = append(plzs, lineTokens[3])
		if _, ok := stateToAmount[lineTokens[5]]; ok {
			stateToAmount[lineTokens[5]] = stateToAmount[lineTokens[5]] + 1
		} else {
			stateToAmount[lineTokens[5]] = 1
		}
		lineId += 1
	}
	if err := scanner.Err(); err != nil {
		log.Printf("Error reading file: %v", err)
		return err
	}

	if err := postcode.UpdateStatesCounties(plzToState, plzToCounty); err != nil {
		return err
	}
	go updateCountyStatePrices(plzs)
	return nil
}

func createReader(fileName string) (*gzip.Reader, *os.File, error) {
	fileName = strings.TrimSpace(fileName)
	if len(fileName) == 0 || len(fileName) > 255 || fileName != filepath.Base(fileName) || fileName == "." || fileName == ".." || strings.ContainsAny(fileName, `/\`) {
		err := fmt.Errorf("invalid import filename: %q", fileName)
		log.Printf("%v\n", err)
		return nil, nil, err
	}
	filePath := strings.TrimSpace(os.Getenv("PLZ_IMPORT_PATH"))
	fullPath := filepath.Join(filePath, fileName)
	log.Printf("File: %v", fullPath)
	file, err := os.Open(fullPath)
	if err != nil {
		log.Printf("Failed to open file: %v, %v\n", fullPath, err.Error())
		return nil, nil, err
	}
	gzReader, err := gzip.NewReader(bufio.NewReader(file))
	if err != nil {
		file.Close()
		log.Printf("Failed to create buffered gzip reader: %v, %v\n", fullPath, err.Error())
		return nil, nil, err
	}

	return gzReader, file, nil
}

func createPostCode(plzContainer *plzContainer) postcode.PostCodeData {
	postCodeData := postcode.PostCodeData{}
	postCodeData.Label = plzContainer.Properties.Label
	postCodeData.PostCode = plzContainer.Properties.Plz
	postCodeData.SquareKM = plzContainer.Properties.SquareKM
	postCodeData.Population = plzContainer.Properties.Population
	postCodeData.CenterLongitude, postCodeData.CenterLatitude = calcCentroid(plzContainer)
	return postCodeData
}

func calcCentroid(plzContainer *plzContainer) (float64, float64) {
	polygonArea := calcPolygonArea(plzContainer)
	//log.Printf("PolygonArea: %v", polygonArea)
	coordinateLists := plzContainer.Geometry.Coordinates
	if polygonArea == 0 || math.IsNaN(polygonArea) || math.IsInf(polygonArea, 0) {
		return averageCoordinates(coordinateLists)
	}
	centerLongitude := 0.0
	centerLatitude := 0.0
	for _, coordinateTuples := range coordinateLists {
		for index, coordinateTuple := range coordinateTuples {
			if index >= len(coordinateTuples)-1 {
				continue
			}
			centerLongitude += (coordinateTuple[0] + coordinateTuples[index+1][0]) * (coordinateTuple[0]*coordinateTuples[index+1][1] - coordinateTuples[index+1][0]*coordinateTuple[1])
			centerLatitude += (coordinateTuple[1] + coordinateTuples[index+1][1]) * (coordinateTuple[0]*coordinateTuples[index+1][1] - coordinateTuples[index+1][0]*coordinateTuple[1])
		}
	}
	centerLongitude = centerLongitude / (6 * polygonArea)
	centerLatitude = centerLatitude / (6 * polygonArea)
	return centerLongitude, centerLatitude
}

func averageCoordinates(coordinateLists []coordinateList) (float64, float64) {
	sumLongitude := 0.0
	sumLatitude := 0.0
	count := 0
	for _, coordinateTuples := range coordinateLists {
		for _, coordinateTuple := range coordinateTuples {
			sumLongitude += coordinateTuple[0]
			sumLatitude += coordinateTuple[1]
			count++
		}
	}
	if count == 0 {
		return 0, 0
	}
	return sumLongitude / float64(count), sumLatitude / float64(count)
}

func calcPolygonArea(plzContainer *plzContainer) float64 {
	coordinateLists := plzContainer.Geometry.Coordinates
	polygonArea := 0.0
	for _, coordinateTuples := range coordinateLists {
		for index, coordinateTuple := range coordinateTuples {
			if index >= len(coordinateTuples)-1 {
				continue
			}
			polygonArea += coordinateTuple[0]*coordinateTuples[index+1][1] - coordinateTuples[index+1][0]*coordinateTuple[1]
		}
	}
	polygonArea = polygonArea / 2
	return polygonArea
}

func updateCountyStatePrices(plzs []string) {
	myGasStations := gasstation.FindByPostCodes(plzs)
	log.Printf("Gasstations: %v", len(myGasStations))
	plzGasStation := make(map[string][]gsmodel.GasStation)
	var gasStationStids []string
	for _, myGasStation := range myGasStations {
		gasStationStids = append(gasStationStids, myGasStation.ID)
		plzGasStation[myGasStation.PostCode] = append(plzGasStation[myGasStation.PostCode], myGasStation)
	}
	myGasPrices := gasstation.FindPricesByStids(&gasStationStids, 5, gasstation.Month, false)
	gasStationIdGasPrices := make(map[string][]gsmodel.GasPrice)
	for _, myGasPrice := range myGasPrices {
		gasStationIdGasPrices[myGasPrice.GasStationID] = append(gasStationIdGasPrices[myGasPrice.GasStationID], myGasPrice)
	}
	postCodeLocations, err := postcode.FindByPlzs(plzs)
	if err != nil {
		log.Printf("Failed to load postcode locations: %v\n", err)
		return
	}
	var stateDatas []pcmodel.StateData
	for _, myPostCodeLocation := range postCodeLocations {
		stateDatas = append(stateDatas, myPostCodeLocation.StateData)

	}
	var countyDatas []pcmodel.CountyData
	for _, myPostCodeLocations := range postCodeLocations {
		countyDatas = append(countyDatas, myPostCodeLocations.CountyData)
	}

	for _, myStateData := range stateDatas {
		calcStateValues(myStateData, plzGasStation, gasStationIdGasPrices)
	}
	for _, myCountyData := range countyDatas {
		calcCountyValues(myCountyData, plzGasStation, gasStationIdGasPrices)
	}
}

func calcStateValues(stateData pcmodel.StateData, plzGasStation map[string][]gsmodel.GasStation, gasStationIdGasPrices map[string][]gsmodel.GasPrice) {

}

func calcCountyValues(countyData pcmodel.CountyData, plzGasStation map[string][]gsmodel.GasStation, gasStationIdGasPrices map[string][]gsmodel.GasPrice) {

}
