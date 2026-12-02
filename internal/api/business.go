package api

import "ninecli/internal/crypto"

// BusinessLogin exchanges the Passport identity for the short business uid
// that the vehicle APIs use.
func (c *Client) BusinessLogin() (map[string]any, error) {
	if c.Tokens == nil || c.Tokens.AccessToken == "" {
		return nil, errNoTokens
	}

	// The login request carries the Passport UUID in the encrypted payload
	// and leaves the business UID unset until the gateway issues one.
	loginClient := *c
	loginTokens := *c.Tokens
	loginTokens.UID = ""
	loginTokens.BizUID = ""
	loginClient.Tokens = &loginTokens
	fields := []crypto.KV{
		{Key: "uuid", Value: c.Tokens.UID},
		{Key: "token", Value: c.Tokens.AccessToken},
		{Key: "refresh_token", Value: c.Tokens.RefreshToken},
		{Key: "region", Value: c.Cfg.Region},
	}
	m, _, err := loginClient.EncryptedPost(c.Hosts.BizHost+"/user/user/login", fields, nil)
	return m, err
}
