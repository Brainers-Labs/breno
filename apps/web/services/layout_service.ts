interface LayoutNode {
  id: string;
  data: any;
  position: { x: number; y: number };
}

export type LayoutType = 'force' | 'circular' | 'grid' | 'hierarchical';

export function applyLayout(nodes: LayoutNode[], layout: LayoutType): LayoutNode[] {
  const count = nodes.length;
  if (count === 0) return [];

  const copy = nodes.map(n => ({
    ...n,
    position: { ...n.position }
  }));

  switch (layout) {
    case 'circular': {
      const radius = Math.max(200, count * 35);
      const centerX = 400;
      const centerY = 300;
      copy.forEach((node, i) => {
        const angle = (i / count) * 2 * Math.PI;
        node.position = {
          x: centerX + radius * Math.cos(angle),
          y: centerY + radius * Math.sin(angle),
        };
      });
      break;
    }
    case 'grid': {
      const cols = Math.ceil(Math.sqrt(count));
      const spacingX = 240;
      const spacingY = 180;
      copy.forEach((node, i) => {
        const row = Math.floor(i / cols);
        const col = i % cols;
        node.position = {
          x: col * spacingX,
          y: row * spacingY,
        };
      });
      break;
    }
    case 'hierarchical': {
      const typeGroups: Record<string, typeof copy> = {};
      copy.forEach(node => {
        const type = node.data?.type || 'CUSTOM';
        if (!typeGroups[type]) typeGroups[type] = [];
        typeGroups[type].push(node);
      });

      const spacingX = 240;
      const spacingY = 220;
      let currentY = 0;

      Object.keys(typeGroups).forEach(type => {
        const groupNodes = typeGroups[type];
        const width = (groupNodes.length - 1) * spacingX;
        const startX = 400 - width / 2;
        groupNodes.forEach((node, i) => {
          node.position = {
            x: startX + i * spacingX,
            y: currentY,
          };
        });
        currentY += spacingY;
      });
      break;
    }
    case 'force':
    default: {
      copy.forEach((node, i) => {
        const ring = Math.floor(i / 10);
        const ringIndex = i % 10;
        const radius = (ring + 1) * 200;
        const angle = (ringIndex / 10) * 2 * Math.PI + ring * 0.5;
        node.position = {
          x: 400 + radius * Math.cos(angle),
          y: 300 + radius * Math.sin(angle),
        };
      });
      break;
    }
  }

  return copy;
}
