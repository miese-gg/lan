package store

import (
	"context"
	"encoding/hex"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"
)

// loadHubKey reads the hub's own key, and creates it at the first start.
func (s *Store) loadHubKey(ctx context.Context) error {
	created, err := btcec.NewPrivateKey()
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO hub_key (id, secret) VALUES (1, ?) ON CONFLICT DO NOTHING", created.Serialize()); err != nil {
		return err
	}
	var secret []byte
	if err := s.db.QueryRowContext(ctx, "SELECT secret FROM hub_key").Scan(&secret); err != nil {
		return err
	}
	s.hubKey, _ = btcec.PrivKeyFromBytes(secret)
	return nil
}

// HubPubkey is the public part of the hub's key. It never changes while the database exists.
func (s *Store) HubPubkey() string {
	return hex.EncodeToString(schnorr.SerializePubKey(s.hubKey.PubKey()))
}
