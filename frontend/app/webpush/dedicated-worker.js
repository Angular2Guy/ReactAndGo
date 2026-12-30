let jwtToken = '';
let tokenIntervalRef;
const isAuthError = (status) => status === 401 || status === 403;
const clearToken = () => {
    jwtToken = '';
    if (!!tokenIntervalRef) {
        clearInterval(tokenIntervalRef);
    }
    /* eslint-disable-next-line no-restricted-globals */
    self.postMessage({ Token: '', Message: 'Unauthorized' });
};
const refreshToken = (myToken) => {
    if (!!tokenIntervalRef) {
        clearInterval(tokenIntervalRef);
    }
    jwtToken = myToken;
    if (!!jwtToken && jwtToken.length > 10) {
        tokenIntervalRef = setInterval(() => {
            const requestOptions = {
                method: 'GET',
                headers: { 'Content-Type': 'application/json', 'Authorization': `Bearer ${jwtToken}` },
            };
            fetch('/api/appuser/refreshtoken', requestOptions).then(async (response) => {
                if (!response.ok) {
                    if (isAuthError(response.status)) {
                        clearToken();
                    }
                    return;
                }
                const result = await response.json().catch(() => null);
                if (result && !result.Message && !!result.Token && result.Token.length > 10) {
                    //console.log('Token refreshed.');
                    jwtToken = result.Token;
                    /* eslint-disable-next-line no-restricted-globals */
                    self.postMessage(result);
                }
                else {
                    clearToken();
                }
            }).catch(() => {
                // network error: keep the current token and retry on the next tick
            });
        }, 45000);
    }
};
let firstNotRequest = true;
let notificationIntervalRef;
/* eslint-disable-next-line no-restricted-globals */
self.addEventListener('message', (event) => {
    const msgData = event.data;
    refreshToken(msgData.jwtToken);
    if (!!notificationIntervalRef) {
        clearInterval(notificationIntervalRef);
    }
    notificationIntervalRef = setInterval(() => {
        if (!jwtToken) {
            clearInterval(notificationIntervalRef);
            firstNotRequest = true;
            return;
        }
        const requestOptions = {
            method: 'GET',
            headers: { 'Content-Type': 'application/json', 'Authorization': `Bearer ${jwtToken}` },
        };
        /* eslint-disable-next-line no-restricted-globals */
        self.fetch(msgData.newNotificationUrl, requestOptions).then(async (result) => {
            if (!result.ok) {
                if (isAuthError(result.status)) {
                    clearToken();
                    clearInterval(notificationIntervalRef);
                    firstNotRequest = true;
                }
                return;
            }
            const resultJson = await result.json().catch(() => null);
            if (!!resultJson && (resultJson === null || resultJson === void 0 ? void 0 : resultJson.length) > 0) {
                /* eslint-disable-next-line no-restricted-globals */
                self.postMessage(resultJson);
                //Notification
                //console.log(Notification.permission);
                if (Notification.permission === 'granted' && !firstNotRequest) {
                    if (resultJson?.length > 0 && resultJson[0]?.Message?.length > 1 && resultJson[0]?.Title?.length > 1) {
                        for (let value of resultJson) {
                            new Notification(value?.Title, { body: value?.Message });
                        }
                    }
                }
                else if (!!firstNotRequest) {
                    firstNotRequest = false;
                }
            }
        }).catch(() => {
            // network error: keep polling on the next tick
        });
    }, 60000);
});
export {};
