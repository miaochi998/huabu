import { ImageOff } from "lucide-react";
import { useEffect, useState, type ReactNode } from "react";

import { cn } from "@/lib/utils";

/** 缩略图：懒加载 + 加载失败占位；资源地址变化时重置失败状态。 */
export function AssetThumb({ src, alt, className, fallbackLabel = "图片暂不可用", overlay }: { src: string; alt: string; className?: string; fallbackLabel?: string; overlay?: ReactNode }) {
    const [failed, setFailed] = useState(false);
    useEffect(() => {
        setFailed(false);
    }, [src]);
    return (
        <>
            {!src || failed ? (
                <span className={cn("cs-thumb-fallback", className)} role="img" aria-label={alt}>
                    <ImageOff aria-hidden />
                    <span>{fallbackLabel}</span>
                </span>
            ) : (
                <img className={className} src={src} alt={alt} loading="lazy" decoding="async" draggable={false} onError={() => setFailed(true)} />
            )}
            {overlay}
        </>
    );
}
