#!/usr/bin/env bash
# 在 macair 上构建 Lab4 镜像并导入 kind
set -e
export PATH=$HOME/bin:/usr/local/bin:$PATH
cd "$(dirname "$0")"

echo "== 构建 gateway =="
docker build --build-arg COMPONENT=gateway -t lab4/gateway:v1 .
echo "== 构建 coordinator =="
docker build --build-arg COMPONENT=coordinator -t lab4/coordinator:v1 .
echo "== 构建 map（三图共用镜像）=="
docker build --build-arg COMPONENT=map -t lab4/map:v1 .

echo "== 导入 kind =="
kind load docker-image lab4/gateway:v1 lab4/coordinator:v1 lab4/map:v1 --name lab4

echo "== 拉取并导入 redis =="
docker pull redis:7-alpine || { docker pull m.daocloud.io/docker.io/library/redis:7-alpine && docker tag m.daocloud.io/docker.io/library/redis:7-alpine redis:7-alpine; }
kind load docker-image redis:7-alpine --name lab4

echo BUILD_LOAD_DONE
