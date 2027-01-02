import { describe, expect, test } from "bun:test";
import { REFERENCE_LIBRARIES, referenceEmbedUrl } from "../src/components/reference/ReferencePickerDialog";

// 显式传入站点 origin：不在测试进程里伪造全局 window，避免污染同进程的其他测试。
const ORIGIN = "https://yingce.bonnei.com";

describe("reference picker vfx tab", () => {
    test("第 6 页签为「特效」，排在五库之后", () => {
        expect(REFERENCE_LIBRARIES.map((item) => item.kind)).toEqual(["composition", "expression", "style", "wardrobe", "appearance", "vfx"]);
        expect(REFERENCE_LIBRARIES[5]).toEqual({ kind: "vfx", label: "特效", title: "特效参考" });
    });

    test("特效嵌入地址指向 /vfx/ 原站图鉴，按入口能力决定是否带示意图按钮", () => {
        const plain = new URL(referenceEmbedUrl("vfx", { variant: "prompt", mode: "video", withReference: false }, undefined, ORIGIN));
        expect(plain.pathname).toBe("/vfx/toy/miorning-vfx-atlas/index.html");
        expect(plain.searchParams.get("embed")).toBe("1");
        expect(plain.searchParams.get("mode")).toBe("video");
        expect(plain.searchParams.get("ref")).toBe("0");
        expect(plain.searchParams.get("target")).toBe("prompt");

        const withRef = new URL(referenceEmbedUrl("vfx", { variant: "prompt", mode: "video", withReference: true }, undefined, ORIGIN));
        expect(withRef.searchParams.get("ref")).toBe("1");
    });

    test("其他五库地址规则不变（不含 ref 参数、不指向 /vfx/）", () => {
        const composition = new URL(referenceEmbedUrl("composition", { variant: "prompt", mode: "image" }, undefined, ORIGIN));
        expect(composition.pathname).toBe("/composition/");
        expect(composition.searchParams.get("embed")).toBe("1");
        expect(composition.searchParams.has("ref")).toBe(false);
        const style = new URL(referenceEmbedUrl("style", { variant: "prompt", mode: "video" }, undefined, ORIGIN));
        expect(style.pathname).toBe("/style/");
        expect(style.searchParams.get("mode")).toBe("video");
    });
});
