import { defineConfig } from 'vite';
import vue2 from '@vitejs/plugin-vue2';
import { fileURLToPath, URL } from 'node:url';

// 构建输出到 dist/，Go 后端 -frontend-dir 指向该目录即可
export default defineConfig({
    plugins: [vue2()],

    resolve: {
        alias: {
            '@': fileURLToPath(new URL('./src', import.meta.url))
        }
    },

    build: {
        outDir: 'dist',
        emptyOutDir: true,
        sourcemap: false,
        chunkSizeWarningLimit: 1200,
        rollupOptions: {
            output: {
                manualChunks: {
                    // 大依赖单独分包，利于长缓存
                    vendor: ['vue'],
                    element: ['element-ui'],
                    axios: ['axios']
                }
            }
        }
    },

    server: {
        port: 5173,
        // 开发时把 /api、/sub 代理到本地 Go 服务
        proxy: {
            '/api': { target: 'http://localhost:8080', changeOrigin: true },
            '/sub': { target: 'http://localhost:8080', changeOrigin: true }
        }
    }
});
