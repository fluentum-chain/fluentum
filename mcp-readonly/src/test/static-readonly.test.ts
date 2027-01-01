import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript";

const packageRoot = fileURLToPath(new URL("../../", import.meta.url));
const srcRoot = join(packageRoot, "src");

function runtimeFiles(dir = srcRoot): string[] {
  const out: string[] = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name);
    const rel = relative(srcRoot, path).split(sep).join("/");
    if (rel === "test") continue;
    if (entry.isDirectory()) out.push(...runtimeFiles(path));
    else out.push(rel);
  }
  return out.sort();
}

const externalImports = new Set([
  "zod",
  "@modelcontextprotocol/sdk/server/mcp.js",
  "@modelcontextprotocol/sdk/server/stdio.js",
]);

const forbiddenNetworkOrExecution = new Set([
  "XMLHttpRequest",
  "WebSocket",
  "EventSource",
  "sendBeacon",
  "require",
  "eval",
  "Function",
]);

function scan(file: string, source: string): { violations: string[]; requests: number } {
  const violations: string[] = [];
  let requests = 0;
  const sf = ts.createSourceFile(file, source, ts.ScriptTarget.Latest, true);
  const report = (node: ts.Node, message: string) => {
    const line = sf.getLineAndCharacterOfPosition(node.getStart(sf)).line + 1;
    violations.push(file + ":" + line + ": " + message);
  };
  const checkImport = (node: ts.Node, specifier: ts.Expression | undefined) => {
    if (!specifier || !ts.isStringLiteral(specifier)) {
      report(node, "non-literal module specifier");
      return;
    }
    const mod = specifier.text;
    const internal = /^\.\.?\//.test(mod) && !mod.split("/").includes("test");
    if (!internal && !externalImports.has(mod)) report(node, "forbidden import " + mod);
  };

  const visit = (node: ts.Node): void => {
    if (ts.isImportDeclaration(node)) {
      checkImport(node, node.moduleSpecifier);
    } else if (ts.isExportDeclaration(node) && node.moduleSpecifier) {
      checkImport(node, node.moduleSpecifier);
    } else if (ts.isImportEqualsDeclaration(node)) {
      report(node, "forbidden import-equals declaration");
    } else if (ts.isImportTypeNode(node)) {
      report(node, "forbidden import type");
    }

    if (ts.isCallExpression(node)) {
      if (node.kind === ts.SyntaxKind.CallExpression && node.expression.kind === ts.SyntaxKind.ImportKeyword) {
        report(node, "dynamic import is forbidden");
      }
      const expr = node.expression;
      const name = ts.isIdentifier(expr)
        ? expr.text
        : ts.isPropertyAccessExpression(expr)
          ? expr.name.text
          : ts.isElementAccessExpression(expr) && ts.isStringLiteral(expr.argumentExpression)
            ? expr.argumentExpression.text
            : "";

      if (name === "fetch" || name === "fetchImpl") {
        requests++;
        const options = node.arguments[1];
        if (file !== "client.ts" || !ts.isPropertyAccessExpression(expr) || expr.getText(sf) !== "this.fetchImpl") {
          report(node, "fetch is only allowed in the central client request");
        }
        if (!options || !ts.isObjectLiteralExpression(options)) {
          report(node, "fetch must have literal request options");
        } else {
          const methods = options.properties.filter(
            (p) => p.name !== undefined && (ts.isIdentifier(p.name) || ts.isStringLiteral(p.name)) && p.name.text === "method",
          );
          const method = methods[0];
          if (
            methods.length !== 1 ||
            !ts.isPropertyAssignment(method) ||
            !ts.isStringLiteral(method.initializer) ||
            method.initializer.text !== "GET" ||
            options.properties.some((p) => ts.isSpreadAssignment(p))
          ) {
            report(node, "fetch method must be the literal GET");
          }
        }
      }
      if (/^(sign|signSync|signDirect|signAmino|signTransaction|broadcastTx|sendTransaction|createPrivateKey|generateKeyPair|generateKeyPairSync)$/.test(name)) {
        report(node, "forbidden signing or broadcasting call " + name);
      }
    }

    if (ts.isIdentifier(node)) {
      if (node.text === "fetch") {
        const parent = node.parent;
        const binding =
          file === "client.ts" &&
          ts.isPropertyAccessExpression(parent) &&
          parent.name === node &&
          parent.expression.getText(sf) === "globalThis";
        if (!binding) report(node, "forbidden direct or aliased fetch");
      }
      if (forbiddenNetworkOrExecution.has(node.text)) report(node, "forbidden API " + node.text);
    }

    if (ts.isPropertyAssignment(node) || ts.isShorthandPropertyAssignment(node)) {
      const prop = ts.isIdentifier(node.name) || ts.isStringLiteral(node.name) ? node.name.text : "";
      if (prop === "method") {
        if (!ts.isPropertyAssignment(node) || !ts.isStringLiteral(node.initializer) || node.initializer.text !== "GET") {
          report(node, "HTTP method other than GET");
        }
      }
    }

    if ((ts.isPropertyAccessExpression(node) || ts.isElementAccessExpression(node))) {
      const name = ts.isPropertyAccessExpression(node)
        ? node.name.text
        : ts.isStringLiteral(node.argumentExpression)
          ? node.argumentExpression.text
          : "";
      if (name === "method" && ts.isBinaryExpression(node.parent) && node.parent.left === node) {
        report(node, "assignment to HTTP method is forbidden");
      }
    }

    if (ts.isStringLiteral(node) || ts.isNoSubstitutionTemplateLiteral(node)) {
      if (/^(POST|PUT|PATCH|DELETE|CONNECT|TRACE)$/i.test(node.text.trim())) {
        report(node, "forbidden HTTP method literal " + node.text);
      }
      if (/cosmwasm|cosmjs|@ethersproject|^ethers$|web3|bip39|bip32|node:crypto|node:child_process|node:fs/i.test(node.text) &&
          /^(?:@?[\w.-]+\/)?[\w./:-]+$/.test(node.text) &&
          /^(?:@cosmjs|@cosmwasm|@ethersproject|ethers|web3|bip39|bip32|node:)/i.test(node.text)) {
        report(node, "forbidden signing, wallet, filesystem, or subprocess module");
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);
  return { violations, requests };
}

describe("Static read-only source audit", () => {
  it("runtime source only performs the single allowed GET request and imports no signing or wallet libraries", () => {
    const files = runtimeFiles();
    assert.ok(files.includes("client.ts"));
    let requests = 0;
    const violations: string[] = [];
    for (const file of files) {
      assert.match(file, /\.ts$/, "unexpected runtime file " + file);
      const result = scan(file, readFileSync(join(srcRoot, file), "utf8"));
      requests += result.requests;
      violations.push(...result.violations);
    }
    assert.deepEqual(violations, []);
    assert.equal(requests, 1, "expected exactly one runtime HTTP request");

    let bindings = 0;
    for (const file of files) {
      const source = readFileSync(join(srcRoot, file), "utf8");
      bindings += [...source.matchAll(/globalThis\.fetch\b/g)].length;
    }
    assert.equal(bindings, 1);

    const pkg = JSON.parse(readFileSync(join(packageRoot, "package.json"), "utf8"));
    assert.deepEqual(Object.keys(pkg.dependencies ?? {}).sort(), ["@modelcontextprotocol/sdk", "zod"]);
    assert.notEqual(pkg.private, true);
    const manifest = JSON.parse(readFileSync(join(packageRoot, "server.json"), "utf8"));
    assert.equal(pkg.mcpName, manifest.name);
    assert.equal(pkg.version, manifest.version);
    assert.equal(pkg.name, manifest.packages[0].identifier);
    assert.equal(pkg.version, manifest.packages[0].version);
  });

  it("static audit detects write requests and signing or wallet imports", () => {
    const bad = [
      'export const options = { method: "POST" };',
      'export const options = { method: "PUT" };',
      'export const options = { method: "DELETE" };',
      'export const options = { "method": "patch" };',
      'fetch("https://example.com", { method: "POST" });',
      'this.fetchImpl("https://example.com");',
      'import { sign } from "node:crypto";',
      'import { DirectSecp256k1HdWallet } from "@cosmjs/proto-signing";',
      'export * from "ethers";',
      'await import("node:child_process");',
      'require("fs");',
    ];
    for (const source of bad) {
      assert.ok(scan("client.ts", source).violations.length > 0, source);
    }
  });
});
