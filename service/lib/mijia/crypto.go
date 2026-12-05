package mijia

import (
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"time"
)

// GenNonce 生成米家请求使用的 nonce：
// 8 字节随机数 + int(millis/60000) 的最小大端编码（不是定长 8 字节，否则服务端会判 auth error）。
func GenNonce() string {
	ms := time.Now().UnixMilli()
	b := make([]byte, 8)
	_, _ = rand.Read(b)

	part2 := uint64(ms / 60000)
	bits := 0
	for v := part2; v > 0; v >>= 1 {
		bits++
	}
	n := (bits + 7) / 8
	if n == 0 {
		n = 1
	}
	b = append(b, make([]byte, n)...)
	for i := 0; i < n; i++ {
		b[8+i] = byte(part2 >> (8 * (n - 1 - i)))
	}
	return base64.StdEncoding.EncodeToString(b)
}

// SignedNonce = Base64(SHA256(Base64Decode(ssecurity) || Base64Decode(nonce)))
func SignedNonce(ssecurityB64, nonceB64 string) string {
	ss, _ := base64.StdEncoding.DecodeString(ssecurityB64)
	nc, _ := base64.StdEncoding.DecodeString(nonceB64)
	buf := make([]byte, 0, len(ss)+len(nc))
	buf = append(buf, ss...)
	buf = append(buf, nc...)
	h := sha256.Sum256(buf)
	return base64.StdEncoding.EncodeToString(h[:])
}

func signRequest(method, uri, signedNonce string, params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sortStrings(keys)

	parts := make([]string, 0, len(keys)+3)
	parts = append(parts, strings.ToUpper(method), uri)
	for _, k := range keys {
		parts = append(parts, k+"="+params[k])
	}
	parts = append(parts, signedNonce)

	h := sha1.Sum([]byte(strings.Join(parts, "&")))
	return base64.StdEncoding.EncodeToString(h[:])
}

func sortStrings(arr []string) {
	for i := 1; i < len(arr); i++ {
		for j := i; j > 0 && arr[j] < arr[j-1]; j-- {
			arr[j], arr[j-1] = arr[j-1], arr[j]
		}
	}
}

// BuildEncParams 生成最终 POST 表单参数：
// 1) 原始参数 + rc4_hash__ 签名
// 2) 所有 value 用 RC4(signedNonce) 加密
// 3) 追加最终 signature / ssecurity / _nonce
func BuildEncParams(uri, method, ssecurity, nonce string, paramsPlain map[string]string) map[string]string {
	signedNonce := SignedNonce(ssecurity, nonce)

	step1 := make(map[string]string, len(paramsPlain)+1)
	for k, v := range paramsPlain {
		step1[k] = v
	}
	step1["rc4_hash__"] = signRequest(method, uri, signedNonce, step1)

	step2 := make(map[string]string, len(step1))
	for k, v := range step1 {
		step2[k] = rc4Encrypt(signedNonce, v)
	}

	result := map[string]string{
		"signature": signRequest(method, uri, signedNonce, step2),
		"ssecurity": ssecurity,
		"_nonce":    nonce,
	}
	for k, v := range step2 {
		result[k] = v
	}
	return result
}

func rc4Encrypt(keyB64, plainText string) string {
	key, _ := base64.StdEncoding.DecodeString(keyB64)
	out := rc4Process(key, []byte(plainText), 1024)
	return base64.StdEncoding.EncodeToString(out)
}

func rc4Decrypt(keyB64, cipherB64 string) []byte {
	key, _ := base64.StdEncoding.DecodeString(keyB64)
	data, _ := base64.StdEncoding.DecodeString(cipherB64)
	return rc4Process(key, data, 1024)
}

// rc4Process 标准 RC4，生成密钥流前先丢弃 discard 字节。
func rc4Process(key, data []byte, discard int) []byte {
	var s [256]byte
	for i := 0; i < 256; i++ {
		s[i] = byte(i)
	}
	j := 0
	for i := 0; i < 256; i++ {
		j = (j + int(s[i]) + int(key[i%len(key)])) & 0xFF
		s[i], s[j] = s[j], s[i]
	}

	i := 0
	j = 0
	next := func() byte {
		i = (i + 1) & 0xFF
		j = (j + int(s[i])) & 0xFF
		s[i], s[j] = s[j], s[i]
		return s[(int(s[i])+int(s[j]))&0xFF]
	}

	for k := 0; k < discard; k++ {
		next()
	}

	out := make([]byte, len(data))
	for k, b := range data {
		out[k] = b ^ next()
	}
	return out
}
