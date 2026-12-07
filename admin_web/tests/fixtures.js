import { test as base, expect } from "@playwright/test";
export const test = base.extend({
  extraHTTPHeaders: async ({ browserName }, provide, testInfo) => {
    let hash = 0;
    for (const char of testInfo.testId + browserName)
      hash = (hash * 31 + char.charCodeAt(0)) >>> 0;
    await provide({ "X-Real-IP": `192.0.2.${1 + (hash % 253)}` });
  },
});
export { expect };
