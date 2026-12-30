//go:build bundled

package client

import (
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

//go:embed mihomo.gz
var embedded string

//go:embed geoip.metadb.gz
var embeddedGeoIP string

//go:embed geosite.dat.gz
var embeddedGeoSite string

//go:embed asn.mmdb.gz
var embeddedASN string

// Set by the release build after verifying the official archive checksum.
var coreHash string

const (
	geoIPHash   = "dcb23b25de6160f033c0cab357e9d611fca1fd635a174e5466e84463a0d536a1"
	geoSiteHash = "d2102ff074f10e8ebdd5d53e34af7c75a72cb1226ae041427e129c43f49eae67"
	asnHash     = "397f7c0549849a70463779c0710aa17c098ab705d98d0231f97e4cf4127a88c8"
)

func init() { bundledCore = extractCore }
func matchesHash(r io.Reader, sum string) bool {
	h := sha256.New()
	_, e := io.Copy(h, r)
	return e == nil && sum == hex.EncodeToString(h.Sum(nil))
}
func extractAsset(dir, name, gzData, sum string, perm os.FileMode) (string, error) {
	if len(sum) != 64 {
		return "", errors.New("缺少内核校验值")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	if i, e := os.Lstat(path); e == nil && i.Mode().IsRegular() && (runtime.GOOS == "windows" || i.Mode().Perm() == perm) {
		if f, err := os.Open(path); err == nil {
			ok := matchesHash(f, sum)
			f.Close()
			if ok {
				return path, nil
			}
		}
	}
	reader, e := gzip.NewReader(strings.NewReader(gzData))
	if e != nil {
		return "", e
	}
	defer reader.Close()
	f, e := os.CreateTemp(dir, ".core-")
	if e != nil {
		return "", e
	}
	defer os.Remove(f.Name())
	valid := matchesHash(io.TeeReader(reader, f), sum)
	e = f.Close()
	if !valid || e != nil {
		return "", errors.New("内核文件损坏，请重新构建")
	}
	if e = os.Chmod(f.Name(), perm); e != nil {
		return "", e
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return "", e
	}
	return path, nil
}
func extractCore(root string) (string, error) {
	if len(coreHash) != 64 {
		return "", errors.New("缺少内核校验值")
	}
	name := "mihomo-" + coreHash[:16]
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path, err := extractAsset(filepath.Join(root, "bin"), name, embedded, coreHash, 0700)
	if err != nil {
		return "", err
	}
	geoDir := filepath.Join(root, "geo")
	for _, g := range []struct{ name, data, sum string }{
		{"geoip.metadb", embeddedGeoIP, geoIPHash},
		{"GeoSite.dat", embeddedGeoSite, geoSiteHash},
		{"ASN.mmdb", embeddedASN, asnHash},
	} {
		if _, err := extractAsset(geoDir, g.name, g.data, g.sum, 0600); err != nil {
			return "", err
		}
	}
	return path, nil
}
