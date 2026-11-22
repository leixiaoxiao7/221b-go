#!/bin/bash
echo "=== 验证 221b-go 文档结构 ==="
echo ""

docs=(
    "START_HERE.md"
    "DELIVERABLES.md"
    "DELIVERY_SUMMARY.md"
    "opus-5.5-complete.md"
    "CLAUDE.md"
    "docs/INDEX.md"
    "docs/KRATOS_ARCHITECTURE_DESIGN_V3.md"
    "docs/IMPLEMENTATION_GUIDE.md"
    "docs/QUICK_REFERENCE.md"
    "docs/database-guide.md"
    "docs/middleware-architecture.md"
)

missing=0
for doc in "${docs[@]}"; do
    if [ -f "$doc" ] || [ -L "$doc" ]; then
        echo "✅ $doc"
    else
        echo "❌ $doc (缺失)"
        missing=$((missing + 1))
    fi
done

echo ""
if [ $missing -eq 0 ]; then
    echo "🎉 全部文档就绪！可以开始开发。"
    exit 0
else
    echo "⚠️  缺失 $missing 个文档，请检查。"
    exit 1
fi
