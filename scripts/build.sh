
SOURCE_FILE_NAME=main
TARGET_FILE_NAME=artifactd
TARGET_NAME=artifactd


#dep ensure -update
rm -fr .${TARGET_NAME}
rm ${TARGET_FILE_NAME}*

CGO_ENABLED=0
# linux
GOOS=linux
GOARCH=amd64
EXT=


#https://golang.google.cn/dl/go1.26.1.linux-amd64.tar.gz
#go env -w GOPROXY=https://goproxy.cn,direct
#go env -w GOINSECURE=mirrors.aliyun.com GOPROXY=https://mirrors.aliyun.com/goproxy/,direct
#go env -w GOINSECURE=mirrors.aliyun.com/goproxy,gonexus.dev,goproxy.io,athens.azurefd.net,gocenter.io,proxy.golang.org,goproxy.cn GOPROXY=https://mirrors.aliyun.com/goproxy/,https://gonexus.dev,https://goproxy.io/,https://athens.azurefd.net,https://gocenter.io,https://proxy.golang.org,https://goproxy.cn
#go env -w GOINSECURE=mirrors.aliyun.com,mirrors.aliyun.com/goproxy,aliyun.com,*aliyun.com,goproxy.io,gocenter.io,proxy.golang.org,goproxy.cn GOPROXY=https://mirrors.aliyun.com/goproxy/,https://goproxy.cn/,https://gocenter.io,https://goproxy.io,direct
go env -w GOINSECURE=goproxy.cn,proxy.golang.org GOPROXY=http://goproxy.cn/,direct
export GOPRIVATE=goproxy.cn,proxy.golang.org

#go env -w GOINSECURE=mirrors.aliyun.com,mirrors.aliyun.com/goproxy,aliyun.com,*aliyun.com,proxy.golang.org,goproxy.cn GOPROXY=https://mirrors.aliyun.com/goproxy/,https://goproxy.cn/,direct
#export GOPRIVATE=mirrors.aliyun.com,mirrors.aliyun.com/goproxy,aliyun.com,*aliyun.com,goproxy.io,gocenter.io,proxy.golang.org,goproxy.cn
go get -u .
echo $GOOS $GOARCH
env  GOOS=${GOOS} GOARCH=${GOARCH}  go build -o ${TARGET_FILE_NAME} -v ${SOURCE_FILE_NAME}.go
chmod +x ${TARGET_FILE_NAME}
tar --exclude=*.gz --exclude=./logs/* --exclude=*.run --exclude=*.git --exclude=*.go  -czvf ${TARGET_NAME}_${GOOS}_${GOARCH}.tar.gz  ${TARGET_FILE_NAME}  config.ini  run.sh stop.sh -C ./ .
cp install.sh ${TARGET_NAME}_${GOOS}_${GOARCH}.run
cat ${TARGET_NAME}_${GOOS}_${GOARCH}.tar.gz >> ${TARGET_NAME}_${GOOS}_${GOARCH}.run
chmod +x ${TARGET_NAME}_${GOOS}_${GOARCH}.run

mv  ${TARGET_NAME}_${GOOS}_${GOARCH}.run ../${TARGET_NAME}.run


