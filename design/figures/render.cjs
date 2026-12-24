// 从 Mermaid 源文件生成正文插图。运行方式见 FOLIO-WRITING-CONVENTIONS.md。
const fs = require("node:fs");
const { chromium } = require("playwright");
(async () => {
  const browser = await chromium.launch({
    executablePath: process.env.CHROME_BIN,
  });
  try {
    const p = await browser.newPage({
      deviceScaleFactor: 1.5,
      viewport: { width: 1600, height: 1200 },
    });
    await p.setContent(
      "<style>body{margin:0;font-family:sans-serif}main{padding:14px;width:max-content}svg{display:block}</style><main></main>",
    );
    await p.addScriptTag({ path: process.argv[2] });
    await p.evaluate(() =>
      mermaid.initialize({
        startOnLoad: false,
        look: "handDrawn",
        handDrawnSeed: 18,
        theme: "base",
        fontFamily: "sans-serif",
        themeVariables: {
          primaryColor: "#dfebff",
          primaryTextColor: "#192d3d",
          primaryBorderColor: "#344354",
          lineColor: "#344354",
          actorBkg: "#dfebff",
          actorBorder: "#344354",
          actorTextColor: "#192d3d",
          noteBkgColor: "#fff0ce",
          noteTextColor: "#293743",
          noteBorderColor: "#785d36",
          signalColor: "#344354",
          signalTextColor: "#1c3043",
          fontSize: "18px",
        },
        flowchart: {
          htmlLabels: false,
          useMaxWidth: false,
          nodeSpacing: 32,
          rankSpacing: 43,
          padding: 12,
        },
        sequence: {
          mirrorActors: false,
          useMaxWidth: false,
          actorMargin: 42,
          height: 45,
          messageMargin: 28,
          diagramMarginY: 8,
        },
      }),
    );
    const dir = __dirname + "/";
    for (const f of fs.readdirSync(dir).filter((x) => x.endsWith(".mmd"))) {
      const raw = fs.readFileSync(dir + f, "utf8");
      await p.evaluate(async (raw) => {
        const main = document.querySelector("main");
        main.innerHTML = "";
        main.innerHTML = (await mermaid.render("drawing", raw)).svg;
        const svg = main.querySelector("svg");
        // 遮住标签后面的连线，避免箭头穿过汉字。
        for (const label of svg.querySelectorAll(".edgeLabel rect")) {
          label.style.fill = "white";
          label.style.opacity = "1";
        }
        if (raw.startsWith("sequence")) {
          // 时序图只给边框加轻微的手绘抖动，保留文字和时间线的对齐。
          svg.insertAdjacentHTML(
            "afterbegin",
            '<defs><filter id="sketch" x="-10%" width="120%" y="-20%" height="140%"><feTurbulence type="fractalNoise" baseFrequency="0.035" numOctaves="3" seed="7" result="noise"/><feDisplacementMap in="SourceGraphic" in2="noise" scale="5" xChannelSelector="R" yChannelSelector="G"/></filter></defs>',
          );
          for (const box of svg.querySelectorAll("rect")) {
            box.setAttribute("filter", "url(#sketch)");
            box.style.strokeWidth = "1.6px";
            box.setAttribute("rx", 6);
          }
        }
      }, raw);
      const main = p.locator("main");
      await main.screenshot({ path: dir + f.replace(".mmd", ".png") });
    }
  } finally {
    await browser.close();
  }
})();
