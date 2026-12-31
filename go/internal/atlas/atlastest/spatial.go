// Package atlastest builds the bounded synthetic signed spatial releases of
// internal/atlas/testdata/spatial-v1 for tests outside the atlas package
// (22 December). It is imported only by tests; the production dataset is
// never downloaded.
package atlastest

import (
	"bytes"
	"compress/zlib"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

func digest(b []byte) string { x := sha256.Sum256(b); return hex.EncodeToString(x[:]) }

var key = ed25519.NewKeyFromSeed(make([]byte, 32))

// PublicKey is the fixture publisher key.
func PublicKey() []byte { return key.Public().(ed25519.PublicKey) }

// canonical: sorted keys, no spaces, numbers as written and a final
// newline (the envelope's signed form for these plain ASCII payloads).
func canonical(v any) []byte {
	raw, _ := json.Marshal(v)
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var x any
	_ = d.Decode(&x)
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(x) // ends with a newline, as the signed canonical form does
	return b.Bytes()
}

func sign(payload map[string]any) []byte {
	pub := PublicKey()
	b, _ := json.Marshal(map[string]any{"payload": payload, "signature": map[string]any{"algorithm": "Ed25519", "key_id": digest(pub)[:16], "value": base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, canonical(payload)))}})
	return b
}

type root struct {
	Bytes  int64    `json:"bytes"`
	Cell   [3]int64 `json:"cell"`
	Count  int64    `json:"count"`
	SHA256 string   `json:"sha256"`
}

type block struct {
	SHA256 string `json:"sha256"`
}

// Release publishes the fixture as release id; changed rebuilds the root at
// cell [1,0,0] with a new index and block (two systems instead of one). It
// returns the server files and the release's signed total.
func Release(testdata, id string, issued time.Time, changed bool) (map[string][]byte, int64) {
	dir := filepath.Join(testdata, "spatial-v1")
	raw, _ := os.ReadFile(filepath.Join(dir, "spatial.json"))
	bubble, _ := os.ReadFile(filepath.Join(dir, "bubble-350.zip"))
	var manifest map[string]any
	_ = json.Unmarshal(raw, &manifest)
	var roots []root
	r, _ := json.Marshal(manifest["roots"])
	_ = json.Unmarshal(r, &roots)
	assets := map[string][]byte{}
	systems := int64(0)
	for i, rt := range roots {
		if changed && rt.Cell == [3]int64{1, 0, 0} {
			points := [][3]int32{{25700, 100, 100}, {25800, 200, 150}}
			frame := make([]byte, 8+12*len(points))
			copy(frame, "ESP1")
			binary.LittleEndian.PutUint32(frame[4:], uint32(len(points)))
			for j, p := range points {
				for a := range 3 {
					binary.LittleEndian.PutUint32(frame[8+j*12+a*4:], uint32(p[a]))
				}
			}
			var z bytes.Buffer
			w := zlib.NewWriter(&z)
			_, _ = w.Write(frame)
			_ = w.Close()
			b := z.Bytes()
			index, _ := json.Marshal([]map[string]any{{"bytes": len(b), "count": 2, "hi": []int{25801, 201, 151}, "lo": []int{25700, 100, 100}, "sha256": digest(b)}})
			assets["assets/blocks/"+digest(b)+".z"] = b
			assets["assets/indexes/"+digest(index)+".json"] = index
			roots[i] = root{Bytes: int64(len(index)), Cell: rt.Cell, Count: 2, SHA256: digest(index)}
			systems += 2
			continue
		}
		index, _ := os.ReadFile(filepath.Join(dir, "indexes", rt.SHA256+".json"))
		assets["assets/indexes/"+rt.SHA256+".json"] = index
		var blocks []block
		_ = json.Unmarshal(index, &blocks)
		for _, bl := range blocks {
			b, _ := os.ReadFile(filepath.Join(dir, "blocks", bl.SHA256+".z"))
			assets["assets/blocks/"+bl.SHA256+".z"] = b
		}
		systems += rt.Count
	}
	manifest["roots"] = roots
	manifest["systems"] = systems
	spatial, _ := json.Marshal(manifest)
	var total int64
	blocks := 0
	for name, b := range assets {
		total += int64(len(b))
		if filepath.Dir(name) == "assets/blocks" {
			blocks++
		}
	}
	source := manifest["source"].(map[string]any)
	d := map[string]any{
		"protocol": "eridion-spatial-distribution-v1", "release_id": id, "format": "eridion-spatial-atlas-v1",
		"frozen_contract_commit": "5d1cbf1aee7a707259000e57ea963175f7cd4f3b",
		"source": map[string]any{"url": "https://www.edsm.net/dump/systemsWithCoordinates.json.gz", "sha256": source["sha256"], "bytes": 100, "etag": nil, "last_modified": nil,
			"downloaded_at": nil, "freshness_verified": true, "freshness_checked_at": nil, "freshness_method": nil, "remote_checksum_verified": false},
		"spatial": map[string]any{"path": "releases/" + id + "/spatial.json", "bytes": len(spatial), "sha256": digest(spatial)},
		"bubble":  map[string]any{"path": "assets/bubbles/" + digest(bubble) + ".zip", "bytes": len(bubble), "sha256": digest(bubble), "radius_ly": 350, "systems": 5},
		"root_ly": 800, "systems": systems, "roots": len(roots), "indexes": len(roots), "blocks": blocks,
		"assets_prefix": "assets/", "assets_total_bytes": total,
	}
	descriptor := sign(d)
	pointer := map[string]any{"protocol": "eridion-spatial-distribution-v1", "release_id": id, "distribution": "releases/" + id + "/distribution.json",
		"distribution_sha256": digest(descriptor), "issued_at": issued.UTC().Format(time.RFC3339Nano), "expires_at": issued.Add(48 * time.Hour).UTC().Format(time.RFC3339Nano)}
	files := map[string][]byte{"latest.json": sign(pointer), "releases/" + id + "/distribution.json": descriptor, "releases/" + id + "/spatial.json": spatial,
		"assets/bubbles/" + digest(bubble) + ".zip": bubble}
	for k, v := range assets {
		files[k] = v
	}
	return files, total
}
