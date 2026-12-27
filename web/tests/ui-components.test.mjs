import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript";

const root = fileURLToPath(new URL("../src/", import.meta.url));

test("业务表单使用共享组件，MCP 页面复用 Button", () => {
  const violations = [];
  for (const relative of fs.readdirSync(root, { recursive: true })) {
    const file = relative.split(path.sep).join("/");
    if (!/\.[jt]sx$/.test(file) || file.startsWith("components/ui/")) continue;
    const source = ts.createSourceFile(
      file,
      fs.readFileSync(path.join(root, file), "utf8"),
      ts.ScriptTarget.Latest,
      false,
      ts.ScriptKind.TSX,
    );
    const tags = new Set(["select", "option", "input", "textarea"]);
    if (
      file.startsWith("mcp/") ||
      /^pages\/(Tools|Endpoints)Page\.tsx$/.test(file)
    )
      tags.add("button");
    function inspect(node) {
      if (ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node)) {
        const tag = node.tagName.getText(source);
        if (tags.has(tag)) {
          const { line } = source.getLineAndCharacterOfPosition(
            node.getStart(source),
          );
          violations.push(
            file + ":" + (line + 1) + " <" + tag + "> 请复用 @/components/ui",
          );
        }
      }
      ts.forEachChild(node, inspect);
    }
    inspect(source);
  }
  assert.deepEqual(violations, []);
});
