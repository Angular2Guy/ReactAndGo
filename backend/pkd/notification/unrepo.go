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
package notification

import (
	"log"
	"react-and-go/pkd/database"
	unmodel "react-and-go/pkd/notification/model"
	"time"

	"gorm.io/gorm"
)

type NotificationMsg struct {
	UserUuid string
	Title    string
	Message  string
	DataJson string
}

func StoreNotifications(notificationMsgs *[]NotificationMsg) error {
	return database.DB.Transaction(func(tx *gorm.DB) error {
		for _, notificationMsg := range *notificationMsgs {
			log.Printf("%v\n", notificationMsg.Title)
			myUserNotification := unmodel.UserNotification{Timestamp: time.Now(), UserUuid: notificationMsg.UserUuid,
				Title: notificationMsg.Title, Message: notificationMsg.Message, DataJson: notificationMsg.DataJson, NotificationSend: false}
			if err := tx.Save(&myUserNotification).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func LoadNotifications(userUuid string, newNotifications bool) ([]unmodel.UserNotification, error) {
	var userNotifications []unmodel.UserNotification
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if newNotifications {
			if err := tx.Where("user_uuid = ? and notification_send = ?", userUuid, false).Order("timestamp desc").Find(&userNotifications).Error; err != nil {
				return err
			}
			for index := range userNotifications {
				userNotifications[index].NotificationSend = true
				if err := tx.Save(&userNotifications[index]).Error; err != nil {
					return err
				}
			}
		} else {
			if err := tx.Where("user_uuid = ?", userUuid).Order("timestamp desc").Find(&userNotifications).Error; err != nil {
				return err
			}
			if len(userNotifications) > 10 {
				var ids []int64
				for _, userNotification := range userNotifications[10:] {
					ids = append(ids, userNotification.ID)
				}
				if err := tx.Delete(&unmodel.UserNotification{}, ids).Error; err != nil {
					return err
				}
				userNotifications = userNotifications[:10]
			}
		}
		return nil
	})
	if err != nil {
		log.Printf("Error loading notifications for %v: %v\n", userUuid, err)
		return nil, err
	}
	return userNotifications, nil
}
