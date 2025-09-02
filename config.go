package main

type Config struct {
	Debug     bool  `json:"debug,omitempty"`
	Timeout   int64 `json:"timeout,omitempty"`
	IdleTimer int64 `json:"idle_timer,omitempty"`
}

var config Config

func SetConfig(conf Config) {
	config = conf
}

func GetConfig() *Config {
	return &config
}
