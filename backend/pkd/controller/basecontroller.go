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
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"react-and-go/pkd/token"
	"strconv"
	"strings"
	"time"

	"github.com/angular2guy/go-actuator"
	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
)

func Start(ctx context.Context, embeddedFiles fs.FS) error {
	apiBase := "/api"
	router := gin.Default()
	router.Use(gzip.Gzip(gzip.DefaultCompression))
	router.POST(apiBase+"/appuser/signin", postSignin)
	router.POST(apiBase+"/appuser/login", postLogin)
	router.GET(apiBase+"/appuser/logout", token.CheckToken, getLogout)
	router.GET(apiBase+"/appuser/location", token.CheckToken, getLocation)
	router.GET(apiBase+"/appuser/refreshtoken", token.CheckToken, getRefreshToken)
	router.POST(apiBase+"/appuser/locationradius", token.CheckToken, postUserLocationRadius)
	router.POST(apiBase+"/appuser/targetprices", token.CheckToken, postTargetPrices)
	router.GET(apiBase+"/config/updategs", token.CheckToken, getUpdateGasStations)
	router.GET(apiBase+"/config/updatepc", token.CheckToken, getPostCodeCoordinates)
	router.GET(apiBase+"/config/updatestatescounties", token.CheckToken, getStateCountyData)
	router.GET(apiBase+"/config/recalcAvgs", token.CheckToken, getRecalcAvgs)
	router.GET(apiBase+"/gasprice/:id", token.CheckToken, getGasPriceByGasStationId)
	router.GET(apiBase+"/gasstation/:id", token.CheckToken, getGasStationById)
	router.GET(apiBase+"/gasprice/avgs/:postcode", token.CheckToken, getAveragePrices)
	router.POST(apiBase+"/gasstation/search/place", token.CheckToken, searchGasStationPlace)
	router.POST(apiBase+"/gasstation/search/location", token.CheckToken, searchGasStationLocation)
	router.GET(apiBase+"/usernotification/new/:useruuid", token.CheckToken, getNewUserNotifications)
	router.GET(apiBase+"/usernotification/current/:useruuid", token.CheckToken, getCurrentUserNotifications)
	router.GET(apiBase+"/postcode/countytimeslots/:postcode", token.CheckToken, getCountyDataByIdWithTimeSlots)
	router.GET(apiBase+"/gasstation/countytimeslots/recalc", token.CheckToken, getRecalcTimeSlots)

	myPort := strings.TrimSpace(os.Getenv("PORT"))
	portNum, err := strconv.Atoi(myPort)
	if err != nil {
		return fmt.Errorf("failed to parse PORT %q: %w", myPort, err)
	}
	if portNum < 1 || portNum > 65535 {
		return fmt.Errorf("invalid PORT %q: must be between 1 and 65535", myPort)
	}
	actuatorHandler := actuator.GetActuatorHandler(&actuator.Config{Port: portNum})
	ginActuatorHandler := func(ctx *gin.Context) {
		actuatorHandler(ctx.Writer, ctx.Request)
	}
	router.GET("/actuator/*endpoint", ginActuatorHandler)

	router.StaticFS("/public", http.FS(embeddedFiles))
	//router.Static("/public", "./public")
	router.NoRoute(func(c *gin.Context) { c.Redirect(http.StatusTemporaryRedirect, "/public") })
	absolutePathKeyFile := strings.TrimSpace(os.Getenv("ABSOLUTE_PATH_KEY_FILE"))
	absolutePathCertFile := strings.TrimSpace(os.Getenv("ABSOLUTE_PATH_CERT_FILE"))
	useTls := len(absolutePathCertFile) >= 2 && len(absolutePathKeyFile) >= 2

	server := &http.Server{
		Addr:              ":" + strconv.Itoa(portNum),
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       120 * time.Second,
	}

	serverErrCh := make(chan error, 1)
	go func() {
		var serveErr error
		if useTls {
			serveErr = server.ListenAndServeTLS(absolutePathCertFile, absolutePathKeyFile)
		} else {
			serveErr = server.ListenAndServe()
		}
		serverErrCh <- serveErr
	}()

	select {
	case err := <-serverErrCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		log.Println("Shutting down HTTP server...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
			return fmt.Errorf("HTTP server shutdown failed: %w", err)
		}
		if err := <-serverErrCh; err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
