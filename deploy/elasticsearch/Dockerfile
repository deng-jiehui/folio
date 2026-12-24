# Elasticsearch + IK 中文分词插件。插件版本必须与 ES 版本完全一致（ADR-0002）。
FROM elasticsearch:8.19.25

RUN bin/elasticsearch-plugin install --batch \
    https://release.infinilabs.com/analysis-ik/stable/elasticsearch-analysis-ik-8.19.25.zip
