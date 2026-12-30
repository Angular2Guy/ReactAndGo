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
package token

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type Role string

const (
	UserRole  Role = "USER"
	GuestRole Role = "GUEST"
)

const (
	HeaderAuth     = "Authorization"
	HeaderBearer   = "Bearer"
	JwtTokenSecret = "JWT_TOKEN_SECRET"
	TokenAuth      = "auth"
	TokenSub       = "sub"
	TokenUuid      = "uuid"
	TokenExp       = "exp"
	TokenLastMsg   = "lastmsg"
	TokenIssuer    = "iss"
	TokenAudience  = "aud"
	TokenIssValue  = "react-and-go"
	TokenAudValue  = "react-and-go-api"
)

type TokenUser struct {
	Username string
	Roles    []string
}

type LoggedOutUserOut struct {
	Username   string
	Uuid       string
	LastLogout time.Time
}

var LoggedOutUsers []LoggedOutUserOut

func CreateToken(tokenUser TokenUser) (string, error) {
	roles := []string{string(GuestRole)}
	var myUuid uuid.UUID
	if myUuid1, err := uuid.NewRandom(); err != nil {
		log.Printf("Uuid creation failed: %v\n", err.Error())
		return "", err
	} else {
		myUuid = myUuid1
		roles = append(roles, string(UserRole))
	}
	tokenTtl := 60
	if len(strings.TrimSpace(os.Getenv("MSG_MESSAGES"))) >= 3 {
		tokenTtl = tokenTtl * 10
	}
	myToken := jwt.NewWithClaims(jwt.SigningMethodHS512, jwt.MapClaims{
		TokenSub:      tokenUser.Username,
		TokenUuid:     myUuid.String(),
		TokenAuth:     strings.Join(roles[:], ","),
		TokenLastMsg:  time.Now().Unix(),
		TokenExp:      time.Now().Add(time.Second * time.Duration(tokenTtl)).Unix(),
		TokenIssuer:   TokenIssValue,
		TokenAudience: TokenAudValue,
	})
	result, err := myToken.SignedString([]byte(os.Getenv(JwtTokenSecret)))
	return result, err
}

func CheckToken(c *gin.Context) {
	//log.Printf("Check token: %v\n", c.Request.Header.Get(HeaderAuth))

	tokenStr := c.Request.Header.Get(HeaderAuth)
	tokenStrs := strings.Split(tokenStr, " ")
	if len(tokenStrs) != 2 || !strings.EqualFold(tokenStrs[0], HeaderBearer) || len(tokenStrs[1]) < 10 {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	token, err := jwt.Parse(tokenStrs[1], func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(os.Getenv(JwtTokenSecret)), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS512.Alg()}), jwt.WithIssuer(TokenIssValue), jwt.WithAudience(TokenAudValue))

	if err != nil {
		log.Printf("Token error: %v\n", err.Error())
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok || !token.Valid {
		log.Printf("Token Claim check failed.\n")
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	username, usernameOk := claims[TokenSub].(string)
	uuid, uuidOk := claims[TokenUuid].(string)
	roles, rolesOk := claims[TokenAuth].(string)
	exp, expOk := claims[TokenExp].(float64)
	lastMsg, lastMsgOk := claims[TokenLastMsg].(float64)
	now := float64(time.Now().Unix())
	if !usernameOk || !uuidOk || !rolesOk || !expOk || !lastMsgOk || len(username) == 0 || len(uuid) < 10 || len(roles) <= 3 || now > exp || now < lastMsg {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	c.Set("user", username)
	c.Set("roles", roles)
	c.Set("uuid", uuid)

	if LoggedOutUser(username, uuid) {
		log.Printf("User logged out.\n")
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}

	c.Next()
}

func LoggedOutUser(username string, uuid string) bool {
	result := false
	for _, myLoggedOutUser := range LoggedOutUsers {
		if myLoggedOutUser.Username == username && myLoggedOutUser.Uuid == uuid {
			result = true
		}
	}
	return result
}
