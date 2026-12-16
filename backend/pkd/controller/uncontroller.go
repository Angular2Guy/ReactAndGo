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
	"log"
	"net/http"
	"react-and-go/pkd/appuser"
	unbody "react-and-go/pkd/controller/unmodel"
	notification "react-and-go/pkd/notification"
	unmodel "react-and-go/pkd/notification/model"

	"github.com/gin-gonic/gin"
)

func isAuthorizedUserUuid(requestedUserUuid string, authenticatedUserUuid string) bool {
	return len(authenticatedUserUuid) > 0 && requestedUserUuid == authenticatedUserUuid
}

func getAuthenticatedUserUuid(c *gin.Context) (string, bool) {
	username, ok := getAuthenticatedUsername(c)
	if !ok {
		return "", false
	}
	userUuid, err := appuser.FindUserUuidByUsername(username)
	if err != nil || len(userUuid) == 0 {
		c.AbortWithStatusJSON(http.StatusUnauthorized, unbody.UnResponse{Message: "Unauthorized"})
		return "", false
	}
	if !isAuthorizedUserUuid(c.Param("useruuid"), userUuid) {
		c.AbortWithStatusJSON(http.StatusForbidden, unbody.UnResponse{Message: "Forbidden"})
		return "", false
	}
	return userUuid, true
}

func getNewUserNotifications(c *gin.Context) {
	userUuid, ok := getAuthenticatedUserUuid(c)
	if !ok {
		return
	}
	myNotifications, err := notification.LoadNotifications(userUuid, true)
	if err != nil {
		log.Printf("getNewUserNotifications: %v\n", err)
		c.JSON(http.StatusInternalServerError, unbody.UnResponse{Message: "Failed."})
		return
	}
	c.JSON(http.StatusOK, mapToUnResponses(myNotifications))
}

func getCurrentUserNotifications(c *gin.Context) {
	userUuid, ok := getAuthenticatedUserUuid(c)
	if !ok {
		return
	}
	myNotifications, err := notification.LoadNotifications(userUuid, false)
	if err != nil {
		log.Printf("getCurrentUserNotifications: %v\n", err)
		c.JSON(http.StatusInternalServerError, unbody.UnResponse{Message: "Failed."})
		return
	}
	c.JSON(http.StatusOK, mapToUnResponses(myNotifications))
}

func mapToUnResponses(myNotifications []unmodel.UserNotification) []unbody.UnResponse {
	var unResponses []unbody.UnResponse
	for _, myNotification := range myNotifications {
		unResponse := unbody.UnResponse{
			Timestamp: myNotification.Timestamp, UserUuid: myNotification.UserUuid, Title: myNotification.Title, Message: myNotification.Message, DataJson: myNotification.DataJson,
		}
		unResponses = append(unResponses, unResponse)
	}
	return unResponses
}
