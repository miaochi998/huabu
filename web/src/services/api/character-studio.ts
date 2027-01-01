import { http } from "@/services/api/request";

/** 人物角色创作 · 保存的方案（Recipes），按登录用户隔离。 */
export type CharacterRecipe = {
    id: string;
    name: string;
    recipeJson: string;
    createdAt: string;
    updatedAt: string;
};

/** 人物角色创作 · 保存的人物角色资产，按登录用户隔离。 */
export type CharacterRole = {
    id: string;
    name: string;
    coverResourceId: string;
    imageResourceIdsJson: string;
    recipeJson: string;
    modelSnapshotJson: string;
    source: string;
    createdAt: string;
    updatedAt: string;
};

export type CreateCharacterRecipeInput = {
    name: string;
    recipeJson: string;
};

export type UpdateCharacterRecipeInput = {
    name?: string;
    recipeJson?: string;
};

export type CreateCharacterRoleInput = {
    name: string;
    coverResourceId: string;
    imageResourceIdsJson: string;
    recipeJson?: string;
    modelSnapshotJson?: string;
};

export type UpdateCharacterRoleInput = Partial<CreateCharacterRoleInput>;

export function listCharacterRecipes() {
    return http.get<{ recipes: CharacterRecipe[] }>("/character-studio/recipes").then((data) => (Array.isArray(data?.recipes) ? data.recipes : []));
}

export function createCharacterRecipe(input: CreateCharacterRecipeInput) {
    return http.post<{ recipe: CharacterRecipe }>("/character-studio/recipes", input).then((data) => data.recipe);
}

export function updateCharacterRecipe(id: string, patch: UpdateCharacterRecipeInput) {
    return http.patch<{ recipe: CharacterRecipe }>(`/character-studio/recipes/${encodeURIComponent(id)}`, patch).then((data) => data.recipe);
}

export function deleteCharacterRecipe(id: string) {
    return http.delete<{ deleted: boolean }>(`/character-studio/recipes/${encodeURIComponent(id)}`).then((data) => data?.deleted !== false);
}

export function listCharacterRoles() {
    return http.get<{ roles: CharacterRole[] }>("/character-studio/roles").then((data) => (Array.isArray(data?.roles) ? data.roles : []));
}

export function createCharacterRole(input: CreateCharacterRoleInput) {
    return http.post<{ role: CharacterRole }>("/character-studio/roles", input).then((data) => data.role);
}

export function updateCharacterRole(id: string, patch: UpdateCharacterRoleInput) {
    return http.patch<{ role: CharacterRole }>(`/character-studio/roles/${encodeURIComponent(id)}`, patch).then((data) => data.role);
}

export function deleteCharacterRole(id: string) {
    return http.delete<{ deleted: boolean }>(`/character-studio/roles/${encodeURIComponent(id)}`).then((data) => data?.deleted !== false);
}
