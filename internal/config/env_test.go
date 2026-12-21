package config

import "testing"

func TestFromEnvironmentNumericValues(t *testing.T) {
	t.Setenv("CONFIG_PORT", "9400")
	t.Setenv("CONFIG_TIMEOUT", "30")
	t.Setenv("CONFIG_CONCURRENCY", "4")
	t.Setenv("CONFIG_DEFAULT_PORT", "8443")
	t.Setenv("CONFIG_DEFAULT_USERNAME", "user")
	t.Setenv("CONFIG_DEFAULT_PASSWORD", "pass")

	c := NewConfig()
	c.FromEnvironment()

	if c.Port != 9400 {
		t.Errorf("Port = %d, want 9400", c.Port)
	}
	if c.Timeout != 30 {
		t.Errorf("Timeout = %d, want 30", c.Timeout)
	}
	if c.Concurrency != 4 {
		t.Errorf("Concurrency = %d, want 4", c.Concurrency)
	}
	if got := c.Hosts["default"].Port; got != 8443 {
		t.Errorf("default host Port = %d, want 8443", got)
	}
}

func TestFromEnvironmentInvalidNumberKeepsValue(t *testing.T) {
	t.Setenv("CONFIG_TIMEOUT", "abc")

	c := NewConfig()
	c.Timeout = 10
	c.FromEnvironment()

	if c.Timeout != 10 {
		t.Errorf("Timeout = %d, want 10", c.Timeout)
	}
}
