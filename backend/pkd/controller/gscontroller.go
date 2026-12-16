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
package controller

import (
	"errors"
	"log"
	"net/http"
	gsclient "react-and-go/pkd/controller/client"
	gsbody "react-and-go/pkd/controller/gsmodel"
	"react-and-go/pkd/gasstation"
	"react-and-go/pkd/postcode"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func getUpdateGasStations(c *gin.Context) {
	if err := gsclient.UpdateGasStations(); err != nil {
		log.Printf("getUpdateGasStations: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Update failed."})
		return
	}
	c.JSON(http.StatusOK, "Done.")
}

func getGasPriceByGasStationId(c *gin.Context) {
	gasstationId := strings.TrimSpace(c.Param("id"))
	if len(gasstationId) == 0 || len(gasstationId) > 64 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request."})
		return
	}
	gsEntity, err := gasstation.FindPricesByStid(gasstationId)
	if err != nil {
		log.Printf("getGasPriceByGasStationId: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Failed."})
		return
	}
	c.JSON(http.StatusOK, gsEntity)
}

func getGasStationById(c *gin.Context) {
	gasstationId := strings.TrimSpace(c.Param("id"))
	if len(gasstationId) == 0 || len(gasstationId) > 64 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request."})
		return
	}
	gsEntity, err := gasstation.FindById(gasstationId)
	if err != nil {
		log.Printf("getGasStationById: %v\n", err)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"message": "Not found."})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"message": "Failed."})
		}
		return
	}
	c.JSON(http.StatusOK, gsEntity)
}

func searchGasStationPlace(c *gin.Context) {
	var searchPlaceBody gsbody.SearchPlaceBody
	if err := c.ShouldBindJSON(&searchPlaceBody); err != nil {
		log.Printf("searchGasStationPlace: %v\n", err)
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request."})
		return
	}
	searchPlaceBody.StationName = strings.TrimSpace(searchPlaceBody.StationName)
	searchPlaceBody.Place = strings.TrimSpace(searchPlaceBody.Place)
	searchPlaceBody.PostCode = strings.TrimSpace(searchPlaceBody.PostCode)
	if len(searchPlaceBody.StationName) > 100 || len(searchPlaceBody.Place) > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request."})
		return
	}
	hasCriteria := false
	if len(searchPlaceBody.StationName) > 0 {
		if len(searchPlaceBody.StationName) < 2 {
			c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request."})
			return
		}
		hasCriteria = true
	}
	if len(searchPlaceBody.Place) > 0 {
		if len(searchPlaceBody.Place) < 2 {
			c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request."})
			return
		}
		hasCriteria = true
	}
	if len(searchPlaceBody.PostCode) > 0 {
		if len(searchPlaceBody.PostCode) < 4 || len(searchPlaceBody.PostCode) > 5 || !isDigits(searchPlaceBody.PostCode) {
			c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request."})
			return
		}
		hasCriteria = true
	}
	if !hasCriteria {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request."})
		return
	}
	gsEntity, err := gasstation.FindBySearchPlace(searchPlaceBody)
	if err != nil {
		log.Printf("searchGasStationPlace: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Failed."})
		return
	}
	c.JSON(http.StatusOK, gsEntity)
}

func searchGasStationLocation(c *gin.Context) {
	var searchLocationBody gsbody.SearchLocation
	if err := c.ShouldBindJSON(&searchLocationBody); err != nil {
		log.Printf("searchGasStationLocation: %v\n", err)
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request."})
		return
	}
	if !validateCoordinates(searchLocationBody.Latitude, searchLocationBody.Longitude) || searchLocationBody.Radius < 0 || searchLocationBody.Radius > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request."})
		return
	}
	gsEntity, err := gasstation.FindBySearchLocation(searchLocationBody)
	if err != nil {
		log.Printf("searchGasStationLocation: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Failed."})
		return
	}
	c.JSON(http.StatusOK, gsEntity)
}

func getRecalcAvgs(c *gin.Context) {
	if err := gasstation.ReCalcCountyStatePrices(); err != nil {
		log.Printf("getRecalcAvgs: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Failed."})
		return
	}
	c.JSON(http.StatusOK, "Done.")
}

func getAveragePrices(c *gin.Context) {
	myPostcode := strings.TrimSpace(c.Param("postcode"))
	if !validatePostcode(myPostcode) {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request."})
		return
	}
	avgPrices, err := postcode.FindAvgsByPostcode(myPostcode)
	if err != nil {
		log.Printf("getAveragePrices: %v\n", err)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"message": "Not found."})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"message": "Failed."})
		}
		return
	}
	c.JSON(http.StatusOK, avgPrices)
}

func getRecalcTimeSlots(c *gin.Context) {
	if err := gasstation.CalcCountyTimeSlots(); err != nil {
		log.Printf("getRecalcTimeSlots: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Failed."})
		return
	}
	c.JSON(http.StatusOK, "Done.")
}
