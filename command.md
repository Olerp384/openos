apt-get update
apt-get install -y golang-go make git
go version
go build ./cmd/minioci
go get golang.org/x/sys/unix
wget -O /tmp/go1.22.5.linux-amd64.tar.gz https://go.dev/dl/go1.22.5.linux-amd64.tar.gz
rm -rf /usr/local/go
tar -C /usr/local -xzf /tmp/go1.22.5.linux-amd64.tar.gz
env PATH=/usr/local/go/bin:$PATH go version
env PATH=/usr/local/go/bin:$PATH go get golang.org/x/sys/unix
env PATH=/usr/local/go/bin:$PATH go build ./cmd/minioci
env PATH=/usr/local/go/bin:$PATH go env GOPATH
rg -n "func Clone" /root/go/pkg/mod -g'*.go'
env PATH=/usr/local/go/bin:$PATH gofmt -w internal/ns/ns.go internal/seccomp/seccomp.go
env PATH=/usr/local/go/bin:$PATH go build ./cmd/minioci
rg -n "func Clone" /usr/local/go/src -g'*.go'
