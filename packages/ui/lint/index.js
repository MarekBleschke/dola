// The lint rules that keep an app on the shared widgets. Plain JavaScript without
// imports, so that an app's eslint.config.js can load it from anywhere.

const where = "Use a widget from @marekbleschke/ui, or add the missing one there: see docs/ui-guide.md.";

const rawControls = new Set(["button", "input", "select", "textarea", "dialog"]);
const widgetPackages = /^(@base-ui|@base-ui-components|@dnd-kit)\//;

const onlySharedWidgets = {
  meta: {
    type: "problem",
    messages: {
      control: `Don't use a raw <{{name}}>. ${where}`,
      package: `Don't import {{name}} directly. ${where}`,
    },
    schema: [],
  },
  create(context) {
    const checkSource = ({ source }) => {
      if (widgetPackages.test(source?.value)) context.report({ node: source, messageId: "package", data: { name: source.value } });
    };
    return {
      JSXOpeningElement({ name: node }) {
        if (rawControls.has(node.name)) context.report({ node, messageId: "control", data: { name: node.name } });
      },
      ImportDeclaration: checkSource,
      ImportExpression: checkSource,
      ExportNamedDeclaration: checkSource,
      ExportAllDeclaration: checkSource,
      TSImportType: checkSource,
    };
  },
};

// Apart from the other rule, so that the comment which disables that one can't hide this.
const exceptionReason = {
  meta: {
    type: "problem",
    messages: {
      reason: "An exception from the shared widgets needs a reason: // eslint-disable-next-line shared-ui/only-shared-widgets -- <why no shared widget fits>. See docs/ui-guide.md.",
    },
    schema: [],
  },
  create(context) {
    const { sourceCode } = context;
    // ESLint counts a comment as disabling what follows its start. A column before the
    // line keeps the report out of that, even where the comment disables every rule.
    const report = ({ loc }) => context.report({ loc: { start: { line: loc.start.line, column: -1 }, end: loc.end }, messageId: "reason" });
    return {
      Program() {
        for (const { type, value, justification, node } of sourceCode.getDisableDirectives().directives) {
          const isException = type !== "enable" && (value === "" || value.includes("shared-ui/"));
          if (isException && !/\p{L}/u.test(justification)) report(node);
        }
        // Turning the other rule off in a comment isn't an exception, even with a reason.
        for (const comment of sourceCode.getInlineConfigNodes()) {
          if (/^\s*eslint\s[^]*shared-ui\//.test(comment.value)) report(comment);
        }
      },
    };
  },
};

// "error" keeps an app on the shared widgets. "off" is for one that hasn't migrated.
export function sharedWidgetsOnly(severity) {
  return {
    plugins: { "shared-ui": { rules: { "only-shared-widgets": onlySharedWidgets, "exception-reason": exceptionReason } } },
    rules: { "shared-ui/only-shared-widgets": severity, "shared-ui/exception-reason": severity },
  };
}
