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
package main

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"react-and-go/pkd/config"
	"react-and-go/pkd/controller"
	"react-and-go/pkd/cron"
	"react-and-go/pkd/database"
	"react-and-go/pkd/database/dbmigrate"
	"react-and-go/pkd/messaging"
	"runtime"
	"syscall"
	"time"
)

var start = time.Now()

//go:embed public
var embeddedFiles embed.FS

func init() {
	log.SetOutput(os.Stdout)
	config.LoadEnvVariables()
	database.ConnectToDB()
	dbmigrate.MigrateDB()
	messaging.Start()
	cron.Start()
}

func main() {
	log.Printf("Startup took: %vms\n", time.Since(start).Milliseconds())
	updateThreadPoolSize()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	serverDone := make(chan error, 1)
	go func() {
		serverDone <- controller.Start(ctx, getPublicFolder())
	}()

	var runErr error
	select {
	case err := <-serverDone:
		if err != nil {
			log.Printf("HTTP server error: %v\n", err)
			runErr = err
		}
		stop()
	case <-ctx.Done():
		log.Println("Shutting down server...")
		select {
		case err := <-serverDone:
			if err != nil {
				log.Printf("HTTP server shutdown error: %v\n", err)
				runErr = err
			}
		case <-time.After(15 * time.Second):
			log.Println("HTTP server shutdown timed out")
		}
	}

	cron.Stop()
	messaging.Stop()

	log.Println("Server exiting")
	if runErr != nil {
		os.Exit(1)
	}
}

func getPublicFolder() fs.FS {
	result, err := fs.Sub(embeddedFiles, "public")
	if err != nil {
		log.Fatalf("%v\n", err)
	}
	return result
}

func updateThreadPoolSize() {
	if runtime.NumCPU() < 12 {
		runtime.GOMAXPROCS(12)
	}
}
