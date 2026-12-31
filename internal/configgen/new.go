// SPDX-License-Identifier: ISC

package configgen

import (
	"encoding/base64"
	"fmt"
	"net/netip"
	"os"

	"github.com/EgolOS/awg-openbsd/internal/awgcrypto"
)

// BuildKeys creates all key material for a new tunnel.
func BuildKeys(p *Params, source *KeySource, peerName, peerAddress string, peerIndex int, serverAddress string, regenHPK bool) (map[string]any, error) {
	keys := map[string]any{"seeded": source.seeded}

	var serverPriv *awgcrypto.Key
	if source.fixedServerPrivate != nil {
		serverPriv = source.fixedServerPrivate
	} else {
		serverPriv = source.PrivateKey("server")
	}
	keys["server_private"] = KeyToBase64(serverPriv)
	pub := serverPriv.PublicKey()
	keys["server_public"] = KeyToBase64(&pub)

	if p.is31() {
		if v, ok := p.Fields["HeaderProtectionKey"]; ok {
			if regenHPK || v == "<generated>" {
				if !regenHPK {
					return nil, refuse("HeaderProtectionKey has no persisted value: refusing to write the <generated> placeholder")
				}
				hpk := source.RandomKey("hpk")
				keys["hpk"] = base64Encode(hpk)
				p.Fields["HeaderProtectionKey"] = keys["hpk"].(string)
			} else {
				keys["hpk"] = v
			}
		}
	} else {
		delete(p.Fields, "HeaderProtectionKey")
	}

	serverV4 := ipv4Subnets(p.Subnets)
	var serverAddr netip.Addr
	var serverNet netip.Prefix
	var err error
	if serverAddress != "" {
		serverAddr, serverNet, err = p.Allocator.claim(serverAddress, "server address")
	} else if len(serverV4) > 0 {
		firstHost := serverV4[0].Addr().Next()
		serverAddr, serverNet, err = p.Allocator.claim(firstHost.String(), "server address")
	} else {
		serverAddr, serverNet, err = p.Allocator.allocate(6)
	}
	if err != nil {
		return nil, err
	}
	keys["server_address"] = fmt.Sprintf("%s/%d", serverAddr, serverNet.Bits())

	if p.DualStack {
		addr6, net6, err := p.Allocator.allocate(6)
		if err != nil {
			return nil, err
		}
		keys["server_address6"] = fmt.Sprintf("%s/%d", addr6, net6.Bits())
	}

	keys["peers"] = []map[string]any{}

	names := []string{peerName}
	if peerName == "" {
		names[0] = "client"
	}
	for _, name := range names {
		if err := validatePeerName(name); err != nil {
			return nil, err
		}
	}
	for i, name := range names {
		priv := source.PrivateKey(fmt.Sprintf("peer:%d:%s", peerIndex, name))
		pub := priv.PublicKey()

		var addr netip.Addr
		var net netip.Prefix
		if peerAddress != "" && i == 0 {
			addr, net, err = p.Allocator.claim(peerAddress, "peer address")
		} else {
			family := 4
			if !hasIPv4Subnet(p.Subnets) {
				family = 6
			}
			addr, net, err = p.Allocator.allocate(family)
		}
		if err != nil {
			return nil, err
		}

		peer := map[string]any{
			"name":        name,
			"private_key": KeyToBase64(priv),
			"public_key":  KeyToBase64(&pub),
			"address":     fmt.Sprintf("%s/%d", addr, net.Bits()),
			"allowed_ip":  formatAllowedIP(addr),
		}

		if p.DualStack {
			addr6, net6, err := p.Allocator.allocate(6)
			if err != nil {
				return nil, err
			}
			peer["address6"] = fmt.Sprintf("%s/%d", addr6, net6.Bits())
			peer["allowed_ip6"] = fmt.Sprintf("%s/128", addr6)
		}

		if p.PSK {
			psk := source.RandomKey(fmt.Sprintf("psk:%d:%s", peerIndex, name))
			peer["psk"] = base64Encode(psk)
		}

		keys["peers"] = append(keys["peers"].([]map[string]any), peer)
	}

	return keys, nil
}

func ipv4Subnets(subnets []netip.Prefix) []netip.Prefix {
	var out []netip.Prefix
	for _, n := range subnets {
		if n.Addr().Is4() {
			out = append(out, n)
		}
	}
	return out
}

func hasIPv4Subnet(subnets []netip.Prefix) bool {
	for _, n := range subnets {
		if n.Addr().Is4() {
			return true
		}
	}
	return false
}

func formatAllowedIP(addr netip.Addr) string {
	if addr.Is4() {
		return fmt.Sprintf("%s/32", addr)
	}
	return fmt.Sprintf("%s/128", addr)
}

func base64Encode(data []byte) string {
	return base64.StdEncoding.EncodeToString(data)
}

// CmdNew implements the 'new' subcommand.
func CmdNew(args *ParamsArgs, outdir string) error {
	p, err := NewParams(args)
	if err != nil {
		return err
	}

	source := NewKeySource(args.Seed)
	keys, err := BuildKeys(p, source, args.PeerName, args.PeerAddress, 0, "", true)
	if err != nil {
		return err
	}

	manifest, _, err := Generate(p, keys, outdir, nil, false)
	if err != nil {
		return err
	}

	body, err := encodeJSONSorted(manifest)
	if err != nil {
		return err
	}
	if _, err := os.Stdout.Write(body); err != nil {
		return err
	}
	return nil
}
