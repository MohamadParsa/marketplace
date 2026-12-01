package commerce

type PurchasePolicy struct {
	Version int      `json:"version"`
	Mode    string   `json:"mode"`
	Roles   []string `json:"roles"`
	Message string   `json:"message"`
}
