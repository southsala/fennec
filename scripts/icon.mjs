import { readFileSync, mkdirSync, writeFileSync } from "node:fs";
import { Resvg } from "@resvg/resvg-js";
const fox = readFileSync("src/assets/fox.svg", "utf8");
const icon = new Resvg(fox, {
  fitTo: { mode: "width", value: 1024 },
});
mkdirSync("resources", { recursive: true });
writeFileSync("resources/icon.png", icon.render().asPng());
for (const badge of [false, true]) {
		const svg = badge
				? fox.replace(
								"</svg>",
								'<circle cx="72" cy="66" r="13" fill="#ff7900" stroke="white" stroke-width="5"/></svg>',
						)
				: fox;
		const tray = new Resvg(svg, { fitTo: { mode: "width", value: 48 } });
		writeFileSync(
				badge ? "resources/tray-updates.png" : "resources/tray.png",
				tray.render().asPng(),
		);
}
