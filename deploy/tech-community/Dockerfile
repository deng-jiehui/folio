# 备用离线构建。先按部署文档核对这三个发行包的摘要。
FROM debian:bookworm-20261123-slim
ADD --chown=1000:0 es.tgz kafka.tgz /opt/
COPY ik.zip /tmp/ik.zip
RUN ln -s /opt/elasticsearch-8.19.25 /usr/share/elasticsearch && \
    ln -s /opt/kafka_2.13-4.3.1 /opt/kafka && \
    mkdir -p /var/lib/kafka/data /usr/share/elasticsearch/data /opt/kafka/logs && \
    chown 1000:0 /var/lib/kafka/data /usr/share/elasticsearch/data /opt/kafka/logs && \
    /usr/share/elasticsearch/bin/elasticsearch-plugin install --batch file:///tmp/ik.zip
ENV JAVA_HOME=/usr/share/elasticsearch/jdk
ENV PATH=/usr/share/elasticsearch/jdk/bin:/usr/share/elasticsearch/bin:/opt/kafka/bin:$PATH
COPY --chmod=755 start-kafka.sh /opt/start-kafka.sh
USER 1000:0
WORKDIR /usr/share/elasticsearch
CMD ["elasticsearch","-Ediscovery.type=single-node","-Expack.security.enabled=false","-Enetwork.host=0.0.0.0","-Eingest.geoip.downloader.enabled=false"]
