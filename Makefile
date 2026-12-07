.PHONY: test backend frontend package

test:
	go test ./... -race -cover

backend:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o mixiavault/rootfs_amd64/bin/mixiavault-bin ./cmd/mixiavault
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o mixiavault/rootfs_arm64/bin/mixiavault-bin ./cmd/mixiavault
	cd launcher && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOTOOLCHAIN=go1.23.12 GOSUMDB=sum.golang.google.cn go build -trimpath -o ../mixiavault/rootfs_amd64/bin/mixiavault .
	cd launcher && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOTOOLCHAIN=go1.23.12 GOSUMDB=sum.golang.google.cn go build -trimpath -o ../mixiavault/rootfs_arm64/bin/mixiavault .
	chmod 0755 mixiavault/rootfs_amd64/bin/mixiavault mixiavault/rootfs_amd64/bin/mixiavault-bin mixiavault/rootfs_arm64/bin/mixiavault mixiavault/rootfs_arm64/bin/mixiavault-bin

frontend:
	cd web && npm ci && npm run build
	rm -rf mixiavault/rootfs_common/www/*
	cp -r web/dist/* mixiavault/rootfs_common/www/

package: backend frontend
	ugcli check --path mixiavault
	cd mixiavault && ugcli pack --arch all --build 1
