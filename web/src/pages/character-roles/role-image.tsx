import { ImageOff } from "lucide-react";
import { useEffect, useState } from "react";

import { cn } from "@/lib/utils";
import { roleImageUrl } from "./role-format";

/**
 * 人物角色图片：缩略图优先走 `?variant=thumbnail`，失败时回退原图，再失败显示占位。
 * 资源 ID 变化时重置失败状态。
 */
export function RoleImage({
    resourceId,
    alt,
    variant = "original",
    className,
    fallbackClassName,
    fallbackLabel = "图片暂不可用",
}: {
    resourceId: string;
    alt: string;
    variant?: "original" | "thumbnail";
    className?: string;
    fallbackClassName?: string;
    fallbackLabel?: string;
}) {
    const [failedStage, setFailedStage] = useState(0);
    useEffect(() => {
        setFailedStage(0);
    }, [resourceId, variant]);

    const thumbnailSrc = roleImageUrl(resourceId, "thumbnail");
    const originalSrc = roleImageUrl(resourceId);
    const maxStage = variant === "thumbnail" ? 2 : 1;
    const failed = !resourceId || failedStage >= maxStage;
    if (failed) {
        return (
            <span className={cn("cr-image-fallback", fallbackClassName)} role="img" aria-label={alt}>
                <ImageOff aria-hidden className="size-5" />
                <span>{fallbackLabel}</span>
            </span>
        );
    }
    const src = variant === "thumbnail" ? (failedStage === 1 ? originalSrc : thumbnailSrc) : originalSrc;
    return <img className={className} src={src} alt={alt} loading="lazy" decoding="async" draggable={false} onError={() => setFailedStage((stage) => stage + 1)} />;
}
