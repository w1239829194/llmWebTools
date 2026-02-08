// 示例插件 - LLM Web Tools

plugin.on("app.startup", function() {
  log.info("示例插件已启动");
  store.set("started_at", Date.now());
});

// 注册自定义 API
plugin.handle("GET", "/stats", function(req) {
  var startedAt = store.get("started_at");
  return {
    status: 200,
    body: {
      plugin: "example-plugin",
      started_at: startedAt,
      uptime_ms: Date.now() - (startedAt || Date.now())
    }
  };
});

plugin.handle("GET", "/hello", function(req) {
  var name = (req.query && req.query.name) ? req.query.name[0] : "World";
  return {
    status: 200,
    body: { message: "Hello, " + name + "!" }
  };
});

log.info("示例插件初始化完成");
