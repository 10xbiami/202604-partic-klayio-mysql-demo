package activities

type KlaviyoProfile struct {
	ID         string `json:"id"`
	Attributes struct {
		Email       *string                `json:"email"`
		PhoneNumber *string                `json:"phone_number"`
		FirstName   *string                `json:"first_name"`
		LastName    *string                `json:"last_name"`
		ExternalID  *string                `json:"external_id"`
		Location    map[string]interface{} `json:"location"`
		Properties  map[string]interface{} `json:"properties"`
		Created     *string                `json:"created"`
		Updated     *string                `json:"updated"`
	} `json:"attributes"`
}

type FetchPageResult struct {
	Profiles   []KlaviyoProfile `json:"profiles"`
	NextCursor string           `json:"next_cursor"`
}
