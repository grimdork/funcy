package funcy

// GetConfig returns a key's value from the config table.
func (cl *Client) GetConfig(key string) string {
	if cl == nil || cl.Conn == nil {
		return ""
	}

	var value string
	err := cl.Conn.QueryRow(cl.ctx(), `select value from config where key = $1`, key).Scan(&value)
	if err != nil {
		return ""
	}

	return value
}
