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
	"fmt"
	"log"
	"math"
	"net/http"
	"path/filepath"
	"react-and-go/pkd/appuser"
	aubody "react-and-go/pkd/controller/aumodel"
	fileim "react-and-go/pkd/fileimport"
	postcode "react-and-go/pkd/postcode"
	pcmodel "react-and-go/pkd/postcode/pcmodel"
	token "react-and-go/pkd/token"
	"strings"

	"github.com/gin-gonic/gin"
)

func getLogout(c *gin.Context) {
	status := http.StatusUnauthorized
	message := "Invalid"
	username, exists1 := c.Get("user")
	uuid, exists2 := c.Get("uuid")
	if exists1 && exists2 {
		token.LoggedOutUsers = appuser.StoreUserLogout(username.(string), uuid.(string))
		if len(token.LoggedOutUsers) > 0 {
			message = ""
			status = http.StatusOK
		}
	}
	c.JSON(status, aubody.AppUserResponse{Token: "", Message: message})
}

func getRefreshToken(c *gin.Context) {
	status := http.StatusUnauthorized
	message := "Invalid"
	result := ""
	userName, exits := c.Get("user")
	roles, exists2 := c.Get("roles")
	if exits && exists2 {
		//jwt token creation
		var err error
		result, err = token.CreateToken(token.TokenUser{Username: userName.(string), Roles: []string{roles.(string)}})
		if err != nil {
			log.Printf("Failed to create jwt token: %v\n", err)
		} else {
			status = http.StatusOK
			message = ""
		}
	}
	c.JSON(status, aubody.AppUserResponse{Token: result, Message: message})
}

func validateCoordinates(latitude float64, longitude float64) bool {
	if math.IsNaN(latitude) || math.IsInf(latitude, 0) || math.IsNaN(longitude) || math.IsInf(longitude, 0) {
		return false
	}
	return latitude >= -90 && latitude <= 90 && longitude >= -180 && longitude <= 180
}

func isDigits(value string) bool {
	if len(value) == 0 {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func validatePostcode(postcodeStr string) bool {
	return len(postcodeStr) > 0 && len(postcodeStr) <= 5 && isDigits(postcodeStr)
}

func validateImportFilename(c *gin.Context) (string, bool) {
	fileName := strings.TrimSpace(c.Query("filename"))
	if len(fileName) == 0 || len(fileName) > 255 || fileName != filepath.Base(fileName) || fileName == "." || fileName == ".." || strings.ContainsAny(fileName, `/\`) {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid filename."})
		return "", false
	}
	return fileName, true
}

func getLocation(c *gin.Context) {
	locationStr := strings.TrimSpace(c.Query("location"))
	if len(locationStr) == 0 || len(locationStr) > 100 {
		c.JSON(http.StatusBadRequest, []aubody.CodeLocationResponse{})
		return
	}
	postCodeLocations, err := postcode.FindLocation(locationStr)
	if err != nil {
		log.Printf("getLocation: %v\n", err)
		c.JSON(http.StatusInternalServerError, []aubody.CodeLocationResponse{})
		return
	}
	//log.Printf("Locations: %v", postCodeLocations)
	myPostCodeLocations := mapToPostCodeLocation(postCodeLocations)
	c.JSON(http.StatusOK, myPostCodeLocations)
}

func mapToPostCodeLocation(postCodeLocations []pcmodel.PostCodeLocation) []aubody.CodeLocationResponse {
	result := []aubody.CodeLocationResponse{}
	for _, postCodeLocation := range postCodeLocations {
		if !math.IsNaN(postCodeLocation.CenterLatitude) && !math.IsNaN(postCodeLocation.CenterLongitude) && !math.IsNaN(float64(postCodeLocation.SquareKM)) {
			myPostCodeLocation := aubody.CodeLocationResponse{
				Longitude:  postCodeLocation.CenterLongitude,
				Latitude:   postCodeLocation.CenterLatitude,
				Label:      postCodeLocation.Label,
				PostCode:   postCodeLocation.PostCode,
				SquareKM:   postCodeLocation.SquareKM,
				Population: postCodeLocation.Population,
			}
			result = append(result, myPostCodeLocation)
		}
	}
	return result
}

func getPostCodeCoordinates(c *gin.Context) {
	fileName, ok := validateImportFilename(c)
	if !ok {
		return
	}
	if err := fileim.UpdatePostCodeCoordinates(fileName); err != nil {
		log.Printf("getPostCodeCoordinates: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Import failed."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Done."})
}

func getStateCountyData(c *gin.Context) {
	fileName, ok := validateImportFilename(c)
	if !ok {
		return
	}
	if err := fileim.UpdateStatesAndCounties(fileName); err != nil {
		log.Printf("getStateCountyData: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Import failed."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Done."})
}

func postSignin(c *gin.Context) {
	//jsonData, err := ioutil.ReadAll(c.Request.Body)
	//fmt.Printf("Json: %v, Err: %v", string(jsonData), err)
	var appUserRequest aubody.AppUserRequest
	if err := c.ShouldBindJSON(&appUserRequest); err != nil {
		log.Printf("postSignin: %v\n", err)
		c.JSON(http.StatusBadRequest, aubody.AppUserResponse{Token: "", Message: "Invalid request."})
		return
	}
	if len(appUserRequest.Username) < 4 || len(appUserRequest.Username) > 64 || len(appUserRequest.Password) < 8 || len(appUserRequest.Password) > 72 {
		c.JSON(http.StatusBadRequest, aubody.AppUserResponse{Token: "", Message: "Invalid request."})
		return
	}
	myAppUser := appuser.AppUserIn{Username: appUserRequest.Username, Password: appUserRequest.Password, Uuid: ""}
	result := appuser.Signin(myAppUser)
	httpResult := http.StatusNotAcceptable
	message := ""
	if result == appuser.Ok {
		httpResult = http.StatusAccepted
	} else if result == appuser.UsernameTaken {
		message = "Username not available."
	} else if result == appuser.Failed {
		message = "Signup failed."
	}
	c.JSON(httpResult, aubody.AppUserResponse{Token: "", Message: message})
}

func postLogin(c *gin.Context) {
	var appUserRequest aubody.AppUserRequest
	if err := c.ShouldBindJSON(&appUserRequest); err != nil {
		log.Printf("postLogin: %v\n", err)
		c.JSON(http.StatusBadRequest, aubody.AppUserResponse{Message: "Invalid request."})
		return
	}
	if len(appUserRequest.Username) == 0 || len(appUserRequest.Username) > 64 || len(appUserRequest.Password) == 0 || len(appUserRequest.Password) > 72 {
		c.JSON(http.StatusBadRequest, aubody.AppUserResponse{Message: "Invalid request."})
		return
	}
	myAppUser := appuser.AppUserIn{Username: appUserRequest.Username, Password: appUserRequest.Password, Uuid: ""}
	result, status, postCode, userUuid, userLongitude, userLatitude, searchRadius, targetE5, targetE10, targetDiesel := appuser.Login(myAppUser)
	var message = ""
	if status != http.StatusOK {
		message = "Login failed."
	}
	appAuResponse := aubody.AppUserResponse{Token: result, Message: message, PostCode: postCode, Uuid: userUuid, Longitude: userLongitude, Latitude: userLatitude,
		SearchRadius: searchRadius, TargetE5: fmt.Sprintf("%v", (float64(targetE5) / 1000)), TargetE10: fmt.Sprintf("%v", (float64(targetE10) / 1000)), TargetDiesel: fmt.Sprintf("%v", (float64(targetDiesel) / 1000))}
	c.JSON(status, appAuResponse)
}

func getAuthenticatedUsername(c *gin.Context) (string, bool) {
	username := c.GetString("user")
	if len(username) == 0 {
		c.AbortWithStatusJSON(http.StatusUnauthorized, aubody.AppUserResponse{Message: "Unauthorized"})
		return "", false
	}
	return username, true
}

func postUserLocationRadius(c *gin.Context) {
	username, ok := getAuthenticatedUsername(c)
	if !ok {
		return
	}
	var appUserRequest aubody.AppUserRequest
	if err := c.ShouldBindJSON(&appUserRequest); err != nil {
		log.Printf("postUserLocationRadius: %v\n", err)
		c.JSON(http.StatusBadRequest, aubody.CodeLocationResponse{Message: "Invalid request."})
		return
	}
	if !validateCoordinates(appUserRequest.Latitude, appUserRequest.Longitude) || appUserRequest.SearchRadius < 0 || appUserRequest.SearchRadius > 1000 || appUserRequest.PostCode < 0 || appUserRequest.PostCode > 99999 {
		c.JSON(http.StatusBadRequest, aubody.CodeLocationResponse{Message: "Invalid request."})
		return
	}
	myAppUser := appuser.AppUserIn{Username: username, PostCode: appUserRequest.PostCode, Uuid: "", Longitude: appUserRequest.Longitude, Latitude: appUserRequest.Latitude, SearchRadius: appUserRequest.SearchRadius}
	result := appuser.StoreLocationAndRadius(myAppUser)
	httpResult := http.StatusOK
	message := "Ok"
	if result == appuser.Failed {
		httpResult = http.StatusInternalServerError
		message = "Failed"
	} else if result != appuser.Ok {
		httpResult = http.StatusBadRequest
		message = "Invalid"
	}
	c.JSON(httpResult, aubody.CodeLocationResponse{Message: message, Label: "", Longitude: appUserRequest.Longitude, Latitude: appUserRequest.Latitude, PostCode: appUserRequest.PostCode, SquareKM: 0, Population: 0})
}

func postTargetPrices(c *gin.Context) {
	username, ok := getAuthenticatedUsername(c)
	if !ok {
		return
	}
	var appUserRequest aubody.AppUserRequest
	if err := c.ShouldBindJSON(&appUserRequest); err != nil {
		log.Printf("postTargetPrices: %v\n", err)
		c.JSON(http.StatusBadRequest, aubody.TargetPricesResponse{Message: "Invalid request."})
		return
	}
	myTargetPrices := appuser.AppTargetIn{Username: username, TargetDiesel: appUserRequest.TargetDiesel, TargetE10: appUserRequest.TargetE10, TargetE5: appUserRequest.TargetE5}
	result := appuser.StoreTargetPrices(myTargetPrices)
	httpResult := http.StatusOK
	message := "Ok"
	if result == appuser.Failed {
		httpResult = http.StatusInternalServerError
		message = "Failed"
	} else if result != appuser.Ok {
		httpResult = http.StatusBadRequest
		message = "Invalid"
	}
	c.JSON(httpResult, aubody.TargetPricesResponse{Message: message, TargetDiesel: appUserRequest.TargetDiesel, TargetE10: appUserRequest.TargetE10, TargetE5: appUserRequest.TargetE5})
}
