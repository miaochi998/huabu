import { describe, expect, test } from "bun:test";
import { readFileSync } from "node:fs";

const read = (path: string) => readFileSync(new URL(path, import.meta.url), "utf8");

describe("skills library · 全员默认可用标识", () => {
    const api = read("../src/services/api/skills.ts");
    const page = read("../src/pages/skills/index.tsx");
    const drawer = read("../src/pages/skills/skill-detail-drawer.tsx");
    const tileCss = read("../src/styles/workspace-product.css");
    const detailCss = read("../src/styles/globals.css");

    test("Skill 类型接收后端 autoAvailable 字段", () => {
        expect(api).toContain("autoAvailable?: boolean");
    });

    test("技能卡在 autoAvailable === true 时展示徽标与说明，加入开关保持不变", () => {
        expect(page).toContain("skill.autoAvailable === true");
        expect(page).toContain("全员默认可用");
        expect(page).toContain("无需加入，小影自动使用");
        expect(page).toContain("管理员公开启用，小影可直接自动使用，无需加入");
        expect(page).toContain('role="note"');
        expect(page).toContain("aria-pressed={skill.isAdded}");
        expect(page).toContain("onClick={onAdd}");
        expect(page).toContain("全员默认可用，无需加入；加入我的技能可用于归类或固定");
        expect(tileCss).toMatch(/\.skill-tile-auto \{[^}]*display: flex;/);
        expect(tileCss).toMatch(/\.skill-tile-auto-label \{[^}]*font-weight: 600;/);
        expect(tileCss).toMatch(/\.skill-tile-auto-hint \{[^}]*text-overflow: ellipsis;/);
    });

    test("技能详情同步展示徽标与默认可用说明", () => {
        expect(drawer).toContain("skill.autoAvailable === true");
        expect(drawer).toContain("全员默认可用");
        expect(drawer).toContain("管理员公开启用，小影可直接自动使用，无需加入");
        expect(drawer).toContain("全员默认可用；加入我的技能用于归类或固定");
        expect(detailCss).toMatch(/\.skill-package-auto \{[^}]*display: inline-flex;/);
        expect(detailCss).toMatch(/\.skill-package-auto \{[\s\S]*?var\(--fs-label\)/);
    });
});
