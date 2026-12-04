package backoffice

import "net/http"

func SetGatewayHTTPForTest(service *Service, client *http.Client) { service.gatewayHTTP = client }
