module github.com/brettski/tlswatch/probe

go 1.26.0

require (
	golang.org/x/crypto/x509roots/fallback v0.0.0-20261222204925-9fdfd382df7f
	golang.org/x/net v0.65.0
)

godebug tlssha1=1
