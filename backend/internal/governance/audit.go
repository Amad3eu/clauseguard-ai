package governance

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/Amad3eu/clauseguard-ai/backend/internal/domain"
)

// GenesisHash é o prev_hash do primeiro elo de cada contrato.
var GenesisHash = strings.Repeat("0", 64)

// Seal calcula o hash do elo a partir do anterior. Mudar qualquer campo de
// qualquer elo antigo quebra todos os hashes seguintes, e Verify acusa.
func Seal(e domain.AuditEntry) string {
	h := sha256.New()
	for _, part := range []string{e.PrevHash, e.ContractID, e.Actor, e.Action, e.Payload, e.At.UTC().Format(time.RFC3339Nano)} {
		h.Write([]byte(part))
		h.Write([]byte{0}) // separador: "ab"+"c" e "a"+"bc" não podem dar o mesmo hash
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Verify devolve -1 se a trilha está íntegra, ou o índice do primeiro elo adulterado.
func Verify(entries []domain.AuditEntry) int {
	prev := GenesisHash
	for i, e := range entries {
		if e.PrevHash != prev || Seal(e) != e.Hash {
			return i
		}
		prev = e.Hash
	}
	return -1
}
