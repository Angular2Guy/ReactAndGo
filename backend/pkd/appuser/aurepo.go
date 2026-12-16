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
package appuser

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	aumodel "react-and-go/pkd/appuser/aumodel"
	"react-and-go/pkd/database"
	token "react-and-go/pkd/token"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type AppUserIn struct {
	Username     string
	Password     string
	PostCode     int32
	Uuid         string
	Language     UserLang
	Latitude     float64
	Longitude    float64
	SearchRadius float64
}

type AppTargetIn struct {
	Username     string
	TargetDiesel string
	TargetE10    string
	TargetE5     string
}

type DbResult int

type UserLang string

const (
	German  UserLang = "de"
	English UserLang = "en"
)

const (
	Ok DbResult = iota
	UsernameTaken
	Invalid
	Failed
)

func FindAllUsers() []aumodel.AppUser {
	var result []aumodel.AppUser
	database.DB.Find(&result)
	return result
}

func FindUserUuidByUsername(username string) (string, error) {
	var appUser aumodel.AppUser
	if err := database.DB.Select("uuid").Where("username = ?", username).First(&appUser).Error; err != nil {
		return "", err
	}
	return appUser.Uuid, nil
}

func StoreUserLogout(username string, uuid string) []token.LoggedOutUserOut {
	database.DB.Delete("last_logout < ?", time.Now().Add(-4*time.Minute))
	loggedOutUser := aumodel.LoggedOutUser{Username: username, Uuid: uuid, LastLogout: time.Now()}
	database.DB.Save(loggedOutUser)
	var loggedOutUsers []aumodel.LoggedOutUser
	database.DB.Find(&loggedOutUsers)
	var results []token.LoggedOutUserOut
	for _, myLoggedOutUser := range loggedOutUsers {
		loggedOutUserOut := token.LoggedOutUserOut{Username: myLoggedOutUser.Username, Uuid: myLoggedOutUser.Uuid, LastLogout: myLoggedOutUser.LastLogout}
		results = append(results, loggedOutUserOut)
	}
	return results
}

func Login(appUserIn AppUserIn) (string, int, int32, string, float64, float64, float64, int, int, int) {
	result := ""
	status := http.StatusUnauthorized
	//log.Printf("%v", appUserIn.Username)
	var appUser aumodel.AppUser
	if err := database.DB.Where("username = ?", appUserIn.Username).First(&appUser); err.Error != nil {
		log.Printf("User not found: %v error: %v\n", appUserIn.Username, err.Error)
		return result, status, 0, "", 0.0, 0.0, 0.0, 0, 0, 0
	}
	if err := bcrypt.CompareHashAndPassword([]byte(appUser.Password), []byte(appUserIn.Password)); err != nil {
		log.Printf("Password wrong. Username: %v\n", appUser.Username)
		return result, status, 0, "", 0.0, 0.0, 0.0, 0, 0, 0
	}
	//jwt token creation
	result, err := token.CreateToken(token.TokenUser{Username: appUser.Username, Roles: []string{"USERS"}})
	if err != nil {
		log.Printf("Failed to create jwt token: %v\n", err)
		return result, status, 0, "", 0.0, 0.0, 0.0, 0, 0, 0
	} else {
		status = http.StatusOK
	}
	return result, status, appUser.PostCode, appUser.Uuid, appUser.Longitude, appUser.Latitude, appUser.SearchRadius, appUser.TargetE5, appUser.TargetE10, appUser.TargetDiesel
}

func Signin(appUserIn AppUserIn) DbResult {
	if len(appUserIn.Username) < 4 || len(appUserIn.Password) < 8 {
		return Invalid
	}
	passwordHash, err := generatePasswordHash(appUserIn.Password)
	if err != nil {
		return Failed
	}
	result := Ok
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		var appUser aumodel.AppUser
		//check usernames
		err := tx.Where("username = ?", appUserIn.Username).First(&appUser).Error
		if err == nil {
			result = UsernameTaken
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		//generate uuid
		myUuid, err := uuid.NewRandom()
		if err != nil {
			return err
		}
		newUser := aumodel.AppUser{Username: appUserIn.Username, Password: passwordHash, Uuid: myUuid.String(), LangKey: string(appUserIn.Language)}
		if err := tx.Create(&newUser).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		log.Printf("Signin failed for username %v: %v\n", appUserIn.Username, err)
		return Failed
	}
	return result
}

func StoreLocationAndRadius(appUserIn AppUserIn) DbResult {
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		var appUser aumodel.AppUser
		if err := tx.Where("username = ?", appUserIn.Username).First(&appUser).Error; err != nil {
			return err
		}
		appUser.Longitude = appUserIn.Longitude
		appUser.Latitude = appUserIn.Latitude
		appUser.SearchRadius = appUserIn.SearchRadius
		appUser.PostCode = appUserIn.PostCode
		return tx.Save(&appUser).Error
	})
	if err != nil {
		log.Printf("StoreLocationAndRadius failed for username %v: %v\n", appUserIn.Username, err)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Invalid
		}
		return Failed
	}
	return Ok
}

func parseTargetPrice(value string) (int, error) {
	targetPrice, err := strconv.ParseInt(strings.ReplaceAll(strings.TrimSpace(value), ".", ""), 10, 32)
	if err != nil {
		return 0, err
	}
	if targetPrice < 0 {
		return 0, fmt.Errorf("target price must not be negative: %v", value)
	}
	return int(targetPrice), nil
}

func StoreTargetPrices(appTargetIn AppTargetIn) DbResult {
	targetDiesel, err := parseTargetPrice(appTargetIn.TargetDiesel)
	if err != nil {
		log.Printf("Invalid TargetDiesel: %v, %v\n", appTargetIn.TargetDiesel, err)
		return Invalid
	}
	targetE10, err := parseTargetPrice(appTargetIn.TargetE10)
	if err != nil {
		log.Printf("Invalid TargetE10: %v, %v\n", appTargetIn.TargetE10, err)
		return Invalid
	}
	targetE5, err := parseTargetPrice(appTargetIn.TargetE5)
	if err != nil {
		log.Printf("Invalid TargetE5: %v, %v\n", appTargetIn.TargetE5, err)
		return Invalid
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		var appUser aumodel.AppUser
		if err := tx.Where("username = ?", appTargetIn.Username).First(&appUser).Error; err != nil {
			return err
		}
		appUser.TargetDiesel = targetDiesel
		appUser.TargetE10 = targetE10
		appUser.TargetE5 = targetE5
		return tx.Save(&appUser).Error
	})
	if err != nil {
		log.Printf("StoreTargetPrices failed for username %v: %v\n", appTargetIn.Username, err)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Invalid
		}
		return Failed
	}
	return Ok
}

func generatePasswordHash(password string) (string, error) {
	hashValue, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("GenerateFromPassword failed: %v\n", err.Error())
		return "", err
	}
	return string(hashValue), nil
}
