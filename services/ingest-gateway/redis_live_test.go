package main

import (
	"testing"
)

func TestOpenLiveRedisFailsClosedInProduction(t *testing.T) {
	client, err := openLiveRedis("", true)
	if err == nil || client != nil {
		t.Fatal("production with an empty REDIS_URL must fail closed")
	}
	client, err = openLiveRedis("   ", true)
	if err == nil || client != nil {
		t.Fatal("blank REDIS_URL must fail closed in production")
	}
	client, err = openLiveRedis("", false)
	if err != nil || client != nil {
		t.Fatalf("development may use the in-memory live map: %v %#v", err, client)
	}
	client, err = openLiveRedis("not a url", false)
	if err == nil {
		t.Fatal("invalid REDIS_URL must error")
	}
	if client != nil {
		_ = client.Close()
	}
}
