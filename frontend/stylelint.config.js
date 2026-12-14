const TOKEN_ONLY = "Use a design token from tokens.css (DESIGN.md 3).";

export default {
  reportNeedlessDisables: true,
  rules: {
    "color-no-hex": [true, { message: TOKEN_ONLY }],
    "color-named": ["never", { message: TOKEN_ONLY }],
    "function-disallowed-list": [
      ["/gradient/i", "rgb", "rgba", "hsl", "hsla", "hwb", "lab", "lch", "oklab", "oklch", "color"],
      { message: "Flat token colors only (DESIGN.md 1, 3)." },
    ],
    "property-disallowed-list": [
      [
        "backdrop-filter",
        "filter",
        "box-shadow",
        "text-shadow",
        "letter-spacing",
        "text-transform",
        "background-image",
      ],
      { message: "Not part of the design (DESIGN.md 1)." },
    ],
    "unit-allowed-list": [["%", "fr", "ms", "deg", "vh", "vw", "dvh", "em"], { message: TOKEN_ONLY }],
    "declaration-property-value-allowed-list": [
      {
        "/^(color|background|background-color|border-color|outline-color|fill|stroke|caret-color)$/": [
          "/^var\\(--color-[a-z-]+\\)$/",
          "transparent",
          "currentcolor",
          "none",
          "inherit",
        ],
        "/^(margin|padding|gap|row-gap|column-gap|inset)(-[a-z-]+)?$/": ["/^((0|auto|var\\(--space-[1-4]\\))\\s*)+$/"],
        "/^border(-(top|right|bottom|left))?$/": [
          "none",
          "/^var\\(--(border|focus)-width\\) solid var\\(--color-[a-z-]+\\)$/",
        ],
        "/^outline$/": ["none", "/^var\\(--focus-width\\) solid var\\(--color-accent\\)$/"],
        "/^(border|outline)-width$/": ["/^var\\(--(border|focus)-width\\)$/"],
        "border-radius": ["0", "50%", "var(--radius)"],
        "font-size": ["/^var\\(--text-(sm|md|lg)\\)$/"],
        "font-family": ["/^var\\(--font-(ui|mono)\\)$/"],
        "font-weight": ["/^var\\(--weight-(regular|medium)\\)$/"],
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
        "unit-allowed-list": null,
      },
    },
  ],
};
