package queries

// RegistrarPollQueueDepth is how many poll messages wait for a registrar
// that is not connected.
type RegistrarPollQueueDepth struct {
	ClID       string `json:"clid"`
	Connection string `json:"connection"`
	Depth      int    `json:"depth"`
}

// UnconnectedRegistrarStanding is where the registrars that are not
// connected stand against the rules.
type UnconnectedRegistrarStanding struct {
	// PollQueueWarning is the threshold in force.
	PollQueueWarning int `json:"pollQueueWarning"`
	// Held are the registrars whose expiry processing is held.
	Held []HeldRegistrar `json:"held"`
	// PollQueues are the registrars with poll messages waiting, deepest
	// first.
	PollQueues []RegistrarPollQueueDepth `json:"pollQueues"`
}

// HeldRegistrar is a registrar whose domains are neither renewed nor
// expired because it is not connected and passed a bound.
type HeldRegistrar struct {
	ClID         string `json:"clid"`
	HeldAt       string `json:"heldAt"` // RFC 3339
	Reason       string `json:"reason"`
	AutoRenewals int    `json:"autoRenewals"`
	// ExpiredDomains is how many of its domains are past their expiry
	// date and waiting: GET /domains/expiring?held=only&clid= lists them.
	ExpiredDomains int `json:"expiredDomains"`
}
