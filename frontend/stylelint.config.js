const TOKEN_ONLY = "Use a design token from tokens.css (DESIGN.md 3).";

export default {
  reportNeedlessDisables: true,
  rules: {
    "color-no-hex": [true, { message: TOKEN_ONLY }],
    "color-named": ["never", { message: TOKEN_ONLY }],
    "function-disallowed-list": [
      ["/gradient/i", "rgb", "rgba", "hsl", "hsla", "hwb", "lab", "lch", "oklab", "oklch", "color"],
      { message: "Define colors, gradients and tints in tokens.css (DESIGN.md 3)." },
    ],
    "property-disallowed-list": [
      ["backdrop-filter", "filter", "text-shadow", "letter-spacing", "text-transform", "background-image"],
      { message: "Not part of the design (DESIGN.md 1)." },
    ],
    "unit-allowed-list": [["%", "fr", "ms", "deg", "vh", "vw", "dvh", "em"], { message: TOKEN_ONLY }],
    "declaration-property-value-allowed-list": [
      {
        "/^background$/": ["/^var\\(--(color|tint|gradient)-[a-z-]+\\)$/", "transparent", "none"],
        "/^box-shadow$/": ["/^var\\(--shadow-[a-z-]+\\)$/", "none"],
        "/^(color|background-color|border-color|outline-color|fill|stroke|caret-color)$/": [
          "/^var\\(--color-[a-z-]+\\)$/",
          "transparent",
          "currentcolor",
          "none",
          "inherit",
        ],
        "/^(margin|padding|gap|row-gap|column-gap|inset)(-[a-z-]+)?$/": ["/^((0|auto|var\\(--space-[1-6]\\))\\s*)+$/"],
        "/^border(-(top|right|bottom|left))?$/": [
          "none",
          "/^var\\(--(border|focus)-width\\) solid var\\(--color-[a-z-]+\\)$/",
        ],
        "/^outline$/": ["none", "/^var\\(--focus-width\\) solid var\\(--color-link\\)$/"],
        "/^(border|outline)-width$/": ["/^var\\(--(border|focus)-width\\)$/"],
        "border-radius": ["0", "50%", "/^var\\(--radius-(xs|sm|md|lg|pill)\\)$/"],
        "font-size": ["/^var\\(--text-(sm|md|lg|xl|brand)\\)$/"],
        "font-family": ["/^var\\(--font-(ui|mono)\\)$/"],
        "font-weight": ["/^var\\(--weight-(regular|medium|bold)\\)$/"],
        "/^transition(-duration)?$/": [
          "/^([a-z-]+ )?var\\(--duration\\)( [a-z-]+)?(, ([a-z-]+ )?var\\(--duration\\)( [a-z-]+)?)*$/",
          "none",
        ],
      },
      { message: TOKEN_ONLY },
    ],
  },
  overrides: [
    {
      files: ["src/styles/tokens.css"],
      rules: {
        "color-no-hex": null,
        "function-disallowed-list": null,
        "unit-allowed-list": null,
      },
    },
  ],
};
