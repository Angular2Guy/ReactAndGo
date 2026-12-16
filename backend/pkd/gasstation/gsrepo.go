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
package gasstation

import (
	"fmt"
	"log"
	gsbody "react-and-go/pkd/controller/gsmodel"
	"react-and-go/pkd/database"
	"react-and-go/pkd/gasstation/gsmodel"
	"react-and-go/pkd/postcode"
	"react-and-go/pkd/postcode/pcmodel"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
)

var updatePriceMutex sync.Mutex

type GasStationPrices struct {
	GasStationID string `gorm:"column:stid"`
	E5           int
	E10          int
	Diesel       int
	Timestamp    time.Time
}

type GasStationImport struct {
	Uuid             string
	StationName      string
	Brand            string
	Street           string
	HouseNumber      string
	PostCode         string
	City             string
	Latitude         float64
	Longitude        float64
	FirstActive      time.Time
	OpeningTimesJson string
}

func UpdateGasStations(gasStations *[]GasStationImport) error {
	if gasStations == nil || len(*gasStations) == 0 {
		log.Printf("gasStations is nil or empty")
		return fmt.Errorf("gas stations import is empty")
	}
	gasStationImportMap := createGasStationImportMap(gasStations)
	log.Printf("GasStations found: %v\n", len(gasStationImportMap))
	gasStationsUpdated := 0
	var values []gsmodel.GasStation
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		err := tx.FindInBatches(&values, 1000, func(tx *gorm.DB, batch int) error {
			var newResults []gsmodel.GasStation
			for _, result := range values {
				importGs, exists := gasStationImportMap[result.ID]
				if exists && strings.TrimSpace(result.OtJson) != strings.TrimSpace(importGs.OpeningTimesJson) {
					result.OtJson = importGs.OpeningTimesJson
					newResults = append(newResults, result)
				}
				delete(gasStationImportMap, result.ID)
			}
			if len(newResults) > 0 {
				if err := tx.Save(&newResults).Error; err != nil {
					return err
				}
			}
			gasStationsUpdated = gasStationsUpdated + len(newResults)
			//tx.RowsAffected // number of records in this batch

			//batch // Batch 1, 2, 3

			// returns error will stop future batches
			return nil
		}).Error
		if err != nil {
			return err
		}
		log.Printf("GasStations updated: %v\n", gasStationsUpdated)
		var resultGs []gsmodel.GasStation
		i := 0
		for _, value := range gasStationImportMap {
			resultGs = append(resultGs, createNewGasStation(value))
			if (i+1)%1000 == 0 || i+1 == len(gasStationImportMap) {
				if err := tx.Save(&resultGs).Error; err != nil {
					return err
				}
				resultGs = nil
			}
			i++
		}
		log.Printf("GasStations new: %v\n", len(gasStationImportMap))
		return nil
	})
	if err != nil {
		log.Printf("Error updating gas stations: %v\n", err)
		return fmt.Errorf("error updating gas stations: %w", err)
	}
	deletedGasStations, err := gasStationsCleanup(gasStations)
	if err != nil {
		log.Printf("Error cleaning up gas stations: %v\n", err)
		return fmt.Errorf("error cleaning up gas stations: %w", err)
	}
	log.Printf("Deleted gas stations without prices and not in import: %v\n", deletedGasStations)
	return nil
}

func gasStationsCleanup(gasStations *[]GasStationImport) (int64, error) {
	var gasStationsWithoutPrices []gsmodel.GasStation
	var gasStationsWithoutPricesNotInImport []gsmodel.GasStation
	var deletedCount int64 = 0
	if gasStations == nil || len(*gasStations) == 0 {
		log.Printf("gasStations is nil or empty")
		return deletedCount, fmt.Errorf("gas stations import is empty")
	}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		gasStationTable := resolveTableName(tx, &gsmodel.GasStation{})
		gasPriceTable := resolveTableName(tx, &gsmodel.GasPrice{})
		notExists := fmt.Sprintf("NOT EXISTS (SELECT 1 FROM %s h WHERE h.stid = %s.id)",
			tx.Statement.Quote(gasPriceTable), tx.Statement.Quote(gasStationTable))
		err := tx.Model(&gsmodel.GasStation{}).
			Where(notExists).
			Find(&gasStationsWithoutPrices).Error
		if err != nil {
			return err
		}
		log.Printf("GasStations without prices: %v\n", len(gasStationsWithoutPrices))
		gasStationsMap := createGasStationImportMap(gasStations)
		for _, gasStation := range gasStationsWithoutPrices {
			if _, found := gasStationsMap[gasStation.ID]; !found {
				gasStationsWithoutPricesNotInImport = append(gasStationsWithoutPricesNotInImport, gasStation)
			}
		}
		log.Printf("GasStations without prices and not in import: %v\n", len(gasStationsWithoutPricesNotInImport))
		if len(gasStationsWithoutPricesNotInImport) > 0 {
			res := tx.Delete(&gasStationsWithoutPricesNotInImport)
			if res.Error != nil {
				return res.Error
			}
			deletedCount = res.RowsAffected
		}
		return nil
	})
	if err != nil {
		log.Printf("Error cleaning up gas stations: %v", err)
		return 0, err
	}
	return deletedCount, nil
}

func resolveTableName(db *gorm.DB, model interface{}) string {
	stmt := &gorm.Statement{DB: db}
	if err := stmt.Parse(model); err != nil {
		return ""
	}
	return stmt.Schema.Table
}

func createGasStationImportMap(gasStations *[]GasStationImport) map[string]GasStationImport {
	gasStationImportMap := make(map[string]GasStationImport)
	if gasStations == nil || len(*gasStations) == 0 {
		return gasStationImportMap
	}
	for _, value := range *gasStations {
		gasStationImportMap[value.Uuid] = value
	}
	return gasStationImportMap
}

func UpdatePrice(gasStationPrices *[]GasStationPrices) {
	if gasStationPrices == nil || len(*gasStationPrices) == 0 {
		log.Printf("No gas station price updates to process")
		return
	}
	updatePriceMutex.Lock()
	defer updatePriceMutex.Unlock()
	stationPricesMap := make(map[string]GasStationPrices)
	var stationPricesKeys []string
	for _, value := range *gasStationPrices {
		stationPricesMap[value.GasStationID] = value
		stationPricesKeys = append(stationPricesKeys, value.GasStationID)
	}
	gasPriceUpdateMap := make(map[string]gsmodel.GasPrice)
	oldGasPriceMap := make(map[string]gsmodel.GasPrice)
	stationPricesDb := FindPricesByStids(&stationPricesKeys, 0, Month, true)
	log.Printf("StationPricesKeys: %v StationPricesDb: %v", len(stationPricesKeys), len(stationPricesDb))
	for _, value := range stationPricesDb {
		if _, found := gasPriceUpdateMap[value.GasStationID]; !found {
			var myChanges = 0
			if stationPricesMap[value.GasStationID].Diesel != value.Diesel {
				myChanges = myChanges + 1
			}
			if stationPricesMap[value.GasStationID].E10 != value.E10 {
				myChanges = myChanges + 16
			}
			if stationPricesMap[value.GasStationID].E5 != value.E5 {
				myChanges = myChanges + 4
			}
			// validation checks
			if stationPricesMap[value.GasStationID].Timestamp.Before(time.Now().Add(time.Hour*-720)) || stationPricesMap[value.GasStationID].Diesel < 0 ||
				stationPricesMap[value.GasStationID].E10 < 0 || stationPricesMap[value.GasStationID].E5 < 0 {
				myChanges = 0
			}
			//log.Printf("GasStation: %v Changes: %v", value.GasStationID, myChanges)
			if myChanges > 0 {
				gasPriceUpdateMap[value.GasStationID] = gsmodel.GasPrice{GasStationID: value.GasStationID, E5: stationPricesMap[value.GasStationID].E5, E10: stationPricesMap[value.GasStationID].E10,
					Diesel: stationPricesMap[value.GasStationID].Diesel, Date: stationPricesMap[value.GasStationID].Timestamp, Changed: myChanges}
				oldGasPriceMap[value.GasStationID] = value
				//value, _ := json.Marshal(gasPriceUpdateMap[value.GasStationID])
				//fmt.Printf("Update: %v\n", string(value))
			}
			delete(stationPricesMap, value.GasStationID)
		}
	}
	stationPricesDb = nil
	handleMaps(stationPricesMap, gasPriceUpdateMap, oldGasPriceMap)
}

func handleMaps(stationPricesMap map[string]GasStationPrices, gasPriceUpdateMap map[string]gsmodel.GasPrice, oldGasPriceMap map[string]gsmodel.GasPrice) {
	if len(stationPricesMap) > 0 {
		var stationIds []string
		for _, stationPrice := range stationPricesMap {
			stationIds = append(stationIds, stationPrice.GasStationID)
		}
		myGasStations := findByIds(&stationIds)
		for _, gasStation := range myGasStations {
			value := stationPricesMap[gasStation.ID]
			gasPriceUpdateMap[value.GasStationID] = gsmodel.GasPrice{GasStationID: value.GasStationID, E5: stationPricesMap[value.GasStationID].E5, E10: stationPricesMap[value.GasStationID].E10,
				Diesel: stationPricesMap[value.GasStationID].Diesel, Date: stationPricesMap[value.GasStationID].Timestamp, Changed: 21}
			log.Printf("GasStation with first price: %v\n", gasStation.ID)
			delete(stationPricesMap, value.GasStationID)
		}
		//create new gas stations
		if len(stationPricesMap) > 0 {
			log.Default().Printf("New GasStations: %v\n", len(stationPricesMap))
		}
	}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		for _, value := range gasPriceUpdateMap {
			if err := tx.Save(&value).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		log.Printf("Error updating prices: %v\n", err)
	}
	log.Printf("Prices updated: %v\n", len(gasPriceUpdateMap))
	sendNotifications(&gasPriceUpdateMap)
	updateCountyStatePrices(&gasPriceUpdateMap, &oldGasPriceMap)
}

func ReCalcCountyStatePrices() error {
	log.Printf("recalcCountyStatePrices started.")
	myStart := time.Now()
	postCodePostCodeLocationMap, idStateDataMap, idCountyDataMap, postCodeGasStationsMap, err := createPostCodeGasStationMaps()
	if err != nil {
		log.Printf("Error loading postcode and gas station data: %v\n", err)
		return err
	}
	//gasStationIdGasPriceMap := createGasStationIdGasPriceMap(&postCodeGasStationsMap, Month)
	resetDataMaps(&idStateDataMap, &idCountyDataMap)
	//sum up prices and count stations
	for _, myPostCodeLocation := range postCodePostCodeLocationMap {
		myPostCode := postcode.FormatPostCode(myPostCodeLocation.PostCode)
		gasStations := postCodeGasStationsMap[myPostCode]
		//log.Printf("gasStationIdGasPriceMap: %v", len(gasStations))
		for _, myGasPrice := range createGasStationIdGasPriceMap(&gasStations, Month) {
			if !isValidPrice(myGasPrice.E5) && !isValidPrice(myGasPrice.E10) && !isValidPrice(myGasPrice.Diesel) {
				continue
			}
			//log.Printf("%v", myGasPrice)
			myStateData := idStateDataMap[int(myPostCodeLocation.StateData.ID)]
			myCountyData := idCountyDataMap[int(myPostCodeLocation.CountyData.ID)]
			myStateData.GasStationNum += 1
			myCountyData.GasStationNum += 1
			if isValidPrice(myGasPrice.E5) {
				myCountyData.GsNumE5 += 1
				myStateData.GsNumE5 += 1
				myStateData.AvgE5 += float64(myGasPrice.E5)
				myCountyData.AvgE5 += float64(myGasPrice.E5)
			}
			if isValidPrice(myGasPrice.E10) {
				myCountyData.GsNumE10 += 1
				myStateData.GsNumE10 += 1
				myStateData.AvgE10 += float64(myGasPrice.E10)
				myCountyData.AvgE10 += float64(myGasPrice.E10)
			}
			if isValidPrice(myGasPrice.Diesel) {
				myCountyData.GsNumDiesel += 1
				myStateData.GsNumDiesel += 1
				myStateData.AvgDiesel += float64(myGasPrice.Diesel)
				myCountyData.AvgDiesel += float64(myGasPrice.Diesel)
			}
			idStateDataMap[int(myPostCodeLocation.StateData.ID)] = myStateData
			idCountyDataMap[int(myPostCodeLocation.CountyData.ID)] = myCountyData
		}
	}
	//log.Printf("e5Count: %v, e10Count: %v, dieselCount: %v", e5Count, e10Count, dieselCount)
	log.Printf("sums for postCodePostCodeLocationMap: %v", len(postCodeGasStationsMap))
	//divide by station count and save
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		for _, myStateData := range idStateDataMap {
			if myStateData.GasStationNum > 0 {
				myStateData.AvgDiesel = averagePrice(myStateData.AvgDiesel, myStateData.GsNumDiesel)
				myStateData.AvgE10 = averagePrice(myStateData.AvgE10, myStateData.GsNumE10)
				myStateData.AvgE5 = averagePrice(myStateData.AvgE5, myStateData.GsNumE5)
				if err := tx.Save(&myStateData).Error; err != nil {
					return err
				}
			}
		}
		for _, myCountyData := range idCountyDataMap {
			if myCountyData.GasStationNum > 0 {
				myCountyData.AvgDiesel = averagePrice(myCountyData.AvgDiesel, myCountyData.GsNumDiesel)
				myCountyData.AvgE10 = averagePrice(myCountyData.AvgE10, myCountyData.GsNumE10)
				myCountyData.AvgE5 = averagePrice(myCountyData.AvgE5, myCountyData.GsNumE5)
				if err := tx.Save(&myCountyData).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		log.Printf("Error saving county and state prices: %v\n", err)
		return fmt.Errorf("error saving county and state prices: %w", err)
	}
	myDuration := time.Since(myStart)
	log.Printf("recalcCountyStatePrices finished for %v states and %v counties in %v.", len(idStateDataMap), len(idCountyDataMap), myDuration)
	return nil
}

func createCodeTimeSliceBuckets(postCodePostCodeLocationMap map[int]pcmodel.PostCodeLocation, postCodeGasStationsMap map[string][]gsmodel.GasStation) map[string]map[time.Time][]gsmodel.GasPrice {
	//gasStationIdGasPriceMap := createGasStationIdGasPriceArrayMap(&postCodeGasStationsMap, Day)
	postCodeTimeSliceBuckets := make(map[string]map[time.Time][]gsmodel.GasPrice)
	for _, myPostCodeLocation := range postCodePostCodeLocationMap {
		myPostCode := postcode.FormatPostCode(myPostCodeLocation.PostCode)
		gasStations := postCodeGasStationsMap[myPostCode]
		gasStationIdGasPriceMap := createGasStationIdGasPriceArrayMap(&gasStations, Day)
		for _, myGasStation := range postCodeGasStationsMap[myPostCode] {
			yesterday := time.Date(time.Now().Year(), time.Now().Month(), time.Now().Day(), 0, 0, 0, 0, time.Local).AddDate(0, 0, -1).Round(time.Hour)
			//yesterday := time.Now().AddDate(0, 0, -1).Round(time.Hour)
			//15 min slices
			timeSlices := make([]time.Time, 0)
			//15 min buckets
			timeSliceBuckets := make(map[time.Time][]gsmodel.GasPrice)
			for myTimeSlice := yesterday; myTimeSlice.Before(time.Now()); myTimeSlice = myTimeSlice.Add(time.Minute * 15).Round(time.Minute) {
				timeSlices = append(timeSlices, myTimeSlice)
				timeSliceBuckets[myTimeSlice] = make([]gsmodel.GasPrice, 0)
			}
			for _, myStationPrice := range gasStationIdGasPriceMap[myGasStation.ID] {
				for i := 0; i < len(timeSlices)-1; i++ {
					if timeSlices[i].Before(myStationPrice.Date) && timeSlices[i+1].After(myStationPrice.Date) {
						timeSliceBuckets[timeSlices[i]] = append(timeSliceBuckets[timeSlices[i]], myStationPrice)
						break
					} else if i == len(timeSlices)-1 && timeSlices[i+1].Before(myStationPrice.Date) {
						timeSliceBuckets[timeSlices[i+1]] = append(timeSliceBuckets[timeSlices[i+1]], myStationPrice)
						break
					}
				}
			}
			for _, myTimeSlice := range timeSlices {
				if myBuckets, ok := postCodeTimeSliceBuckets[myPostCode]; ok {
					myBuckets[myTimeSlice] = append(myBuckets[myTimeSlice], timeSliceBuckets[myTimeSlice]...)
				} else {
					postCodeTimeSliceBuckets[myPostCode] = timeSliceBuckets
				}
			}
		}
	}
	return postCodeTimeSliceBuckets
}

func createTimeSliceBuckets(myCountyData pcmodel.CountyData, postCodePostCodeLocationMap map[int]pcmodel.PostCodeLocation, postCodeTimeSliceBuckets map[string]map[time.Time][]gsmodel.GasPrice) map[time.Time][]gsmodel.GasPrice {
	timeSliceBuckets := make(map[time.Time][]gsmodel.GasPrice)
	var myPostCodeLocations []pcmodel.PostCodeLocation
	for _, myPostCodeLocation := range postCodePostCodeLocationMap {
		if myPostCodeLocation.CountyDataID == myCountyData.ID && myCountyData.County != "Kreisfrei" {
			myPostCodeLocations = append(myPostCodeLocations, myPostCodeLocation)
		}
	}
	log.Printf("myPostCodeLocations: %v postcode: %v\n", len(myPostCodeLocations), myCountyData.County)
	for _, myPcLocation := range myPostCodeLocations {
		//log.Printf("postCodeLocations: %v\n", len(myPcLocation.CountyData.PostCodeLocations))
		myPostCode := postcode.FormatPostCode(myPcLocation.PostCode)
		if myBuckets, ok := postCodeTimeSliceBuckets[myPostCode]; ok {
			for mySlice, myNewPrices := range myBuckets {
				if myOldPrices, ok := timeSliceBuckets[mySlice]; ok {
					timeSliceBuckets[mySlice] = append(myOldPrices, myNewPrices...)
				} else {
					timeSliceBuckets[mySlice] = myNewPrices
				}
			}
		}
	}
	return timeSliceBuckets
}

func createTimeSlicesPriceSums(myCountyData pcmodel.CountyData, timeSliceBuckets map[time.Time][]gsmodel.GasPrice) map[time.Time]pcmodel.CountyTimeSlot {
	timeSlicesPriceSums := make(map[time.Time]pcmodel.CountyTimeSlot)
	for mySlice, myPrices := range timeSliceBuckets {
		latestPriceByStation := make(map[string]gsmodel.GasPrice, len(myPrices))
		for _, myPrice := range myPrices {
			existing, found := latestPriceByStation[myPrice.GasStationID]
			if !found || myPrice.Date.After(existing.Date) {
				latestPriceByStation[myPrice.GasStationID] = myPrice
			}
		}
		var e5Sum, e10Sum, dieselSum, e5Num, e10Num, dieselNum, gsNum int64 = 0, 0, 0, 0, 0, 0, 0
		for _, myPrice := range latestPriceByStation {
			if isValidPrice(myPrice.E5) {
				e5Num += 1
				e5Sum += int64(myPrice.E5)
			}
			if isValidPrice(myPrice.E10) {
				e10Sum += int64(myPrice.E10)
				e10Num += 1
			}
			if isValidPrice(myPrice.Diesel) {
				dieselSum += int64(myPrice.Diesel)
				dieselNum += 1
			}
			if isValidPrice(myPrice.E5) || isValidPrice(myPrice.E10) || isValidPrice(myPrice.Diesel) {
				gsNum += 1
			}
		}
		if gsNum > 0 {
			myCountyTimeSlot := pcmodel.CountyTimeSlot{
				StartDate:    mySlice,
				CountyDataID: myCountyData.ID,
				CountyData:   myCountyData,
				GsAvgValues: pcmodel.GsAvgValues{
					GasStationNum: int(gsNum),
					GsNumDiesel:   int(dieselNum),
					GsNumE10:      int(e10Num),
					GsNumE5:       int(e5Num),
					AvgE5:         divZeroCheck(e5Sum, e5Num),
					AvgE10:        divZeroCheck(e10Sum, e10Num),
					AvgDiesel:     divZeroCheck(dieselSum, dieselNum),
				},
			}
			timeSlicesPriceSums[mySlice] = myCountyTimeSlot
		}
	}
	return timeSlicesPriceSums
}

func isValidPrice(price int) bool {
	return price > 10
}

func averagePrice(sum float64, count int) float64 {
	if count <= 0 {
		return 0
	}
	return sum / float64(count)
}

func divZeroCheck(number int64, divisor int64) float64 {
	if divisor == 0 {
		return 0
	}
	return float64(number) / float64(divisor)
}

func CalcCountyTimeSlots() error {
	log.Printf("calcCountyTimeSlots started.")
	myStart := time.Now()
	postCodePostCodeLocationMap, _, idCountyDataMap, postCodeGasStationsMap, err := createPostCodeGasStationMaps()
	if err != nil {
		log.Printf("Error loading postcode and gas station data: %v\n", err)
		return err
	}

	postCodeTimeSliceBuckets := createCodeTimeSliceBuckets(postCodePostCodeLocationMap, postCodeGasStationsMap)
	//log.Printf("postCodeTimeSliceBuckets: %v\n", len(postCodeGasStationsMap))
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		return tx.Unscoped().Where("1=1").Delete(&pcmodel.CountyTimeSlot{}).Error
	})
	if err != nil {
		log.Printf("Error deleting county time slots: %v\n", err)
		return fmt.Errorf("error deleting county time slots: %w", err)
	}
	//log.Printf("idCountyDataMap: %v\n", len(idCountyDataMap))
	//calc average changes in 10 min slots
	for _, myCountyData := range idCountyDataMap {
		//10 min buckets
		timeSliceBuckets := createTimeSliceBuckets(myCountyData, postCodePostCodeLocationMap, postCodeTimeSliceBuckets)
		//log.Printf("createTimeSliceBuckets: %v\n", len(timeSliceBuckets))
		timeSlicesPriceSums := createTimeSlicesPriceSums(myCountyData, timeSliceBuckets)
		err := database.DB.Transaction(func(tx *gorm.DB) error {
			for _, myCountyTimeSlots := range timeSlicesPriceSums {
				if err := tx.Save(&myCountyTimeSlots).Error; err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			log.Printf("Error saving county time slots: %v\n", err)
			return fmt.Errorf("error saving county time slots: %w", err)
		}
	}
	//store changes in countytimeslots
	myDuration := time.Since(myStart)
	log.Printf("calcCountyTimeSlots finished for %v counties in %v.", len(idCountyDataMap), myDuration)
	return nil
}

func FindById(id string) (gsmodel.GasStation, error) {
	var myGasStation gsmodel.GasStation
	if err := database.DB.Where("id = ?", id).Preload("GasPrices", func(db *gorm.DB) *gorm.DB {
		return db.Order("date DESC").Limit(20)
	}).First(&myGasStation).Error; err != nil {
		log.Printf("Error loading gas station %v: %v\n", id, err)
		return myGasStation, err
	}
	return myGasStation, nil
}

func FindPricesByStids(stids *[]string, resultLimit int, timeframe TimeFrame, onlyLastUpdate bool) []gsmodel.GasPrice {
	myGasPrice := findPricesByStids(stids, resultLimit, timeframe, onlyLastUpdate)
	return myGasPrice
}

func FindByPostCodes(postcodes []string) []gsmodel.GasStation {
	chunks := createChunks(&postcodes)
	var gasStations []gsmodel.GasStation
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		for _, chunk := range chunks {
			var myGasStations []gsmodel.GasStation
			if err := tx.Where("post_code IN ?", chunk).Find(&myGasStations).Error; err != nil {
				return err
			}
			gasStations = append(gasStations, myGasStations...)
		}
		return nil
	})
	if err != nil {
		log.Printf("Error loading gas stations by postcodes: %v\n", err)
	}
	return gasStations
}

func FindPricesByStid(stid string) ([]gsmodel.GasPrice, error) {
	var myGasPrice []gsmodel.GasPrice
	if err := database.DB.Where("stid = ?", stid).Order("date desc").Find(&myGasPrice).Error; err != nil {
		log.Printf("Error loading gas prices for %v: %v\n", stid, err)
		return myGasPrice, err
	}
	return myGasPrice, nil
}

func FindBySearchPlace(searchPlace gsbody.SearchPlaceBody) ([]gsmodel.GasStation, error) {
	var gasStations []gsmodel.GasStation
	var query = database.DB
	if len(strings.TrimSpace(searchPlace.Place)) >= 2 {
		query = query.Where("name LIKE ?", "%"+strings.TrimSpace(searchPlace.Place)+"%")
	}
	if len(strings.TrimSpace(searchPlace.PostCode)) >= 4 {
		query = query.Where("post_code LIKE ?", "%"+strings.TrimSpace(searchPlace.PostCode)+"%")
	}
	if len(strings.TrimSpace(searchPlace.StationName)) >= 2 {
		query = query.Where("name LIKE ?", "%"+strings.TrimSpace(searchPlace.StationName)+"%")
	}
	if err := query.Preload("GasPrices", func(db *gorm.DB) *gorm.DB {
		return db.Order("date DESC").Limit(50)
	}).Find(&gasStations).Error; err != nil {
		log.Printf("Error loading gas stations by search place: %v\n", err)
		return gasStations, err
	}
	return gasStations, nil
}

func FindBySearchLocation(searchLocation gsbody.SearchLocation) ([]gsmodel.GasStation, error) {
	var gasStations []gsmodel.GasStation
	myRadius := searchLocation.Radius + 0.1
	if myRadius > 20.0 {
		myRadius = 20.1
	}
	minMax := calcMinMaxSquare(searchLocation.Longitude, searchLocation.Latitude, myRadius)
	//fmt.Printf("WestLat: %v, WestLng: %v\n", westLat, westLng)
	//fmt.Printf("MinLat: %v, MinLng: %v, MaxLat: %v, MaxLng: %v\n", minMax.MinLat, minMax.MinLng, minMax.MaxLat, minMax.MaxLng)
	if err := database.DB.Where("lat >= ? and lat <= ? and lng >= ? and lng <= ?", minMax.MinLat, minMax.MaxLat, minMax.MinLng, minMax.MaxLng).Preload("GasPrices", func(db *gorm.DB) *gorm.DB {
		return db.Order("date DESC").Limit(100)
	}).Find(&gasStations).Error; err != nil {
		log.Printf("Error loading gas stations by search location: %v\n", err)
		return gasStations, err
	}
	//filter for stations in circle
	filteredGasStations := []gsmodel.GasStation{}
	for _, myGasStation := range gasStations {
		distance, bearing := myGasStation.CalcDistanceBearing(searchLocation.Latitude, searchLocation.Longitude)
		//fmt.Printf("Distance: %v, Bearing: %v\n", distance, bearing)
		if distance < myRadius && bearing > -1.0 {
			filteredGasStations = append(filteredGasStations, myGasStation)
		}
	}
	return filteredGasStations, nil
}

func CleanupOldPrices() error {
	log.Printf("CleanupOldPrices started.")
	myStart := time.Now()

	err := database.DB.Transaction(func(tx *gorm.DB) error {
		myTimeFrame := time.Now().Add(time.Hour * -1080)
		dateStr := fmt.Sprintf("%04d-%02d-%02d", myTimeFrame.Year(), myTimeFrame.Month(), myTimeFrame.Day())
		return tx.Where("date < date(?) ", dateStr).Delete(&gsmodel.GasPrice{}).Error
	})
	if err != nil {
		log.Printf("Error deleting old prices: %v\n", err)
		return err
	}

	myDuration := time.Since(myStart)
	log.Printf("CleanupOldPrices finished in %v.", myDuration)
	return nil
}
