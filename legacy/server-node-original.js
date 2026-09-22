const express = require('express');
const { exec } = require('child_process');
const path = require('path');
const multer = require('multer');
const fs = require('fs');
const AdmZip = require('adm-zip');

const app = express();
const port = 8341;

const currentDir = process.cwd(); 
const upload = multer({ dest: path.join(currentDir, 'uploads/') });
const apksDir = path.join(currentDir, 'apks');
if (!fs.existsSync(apksDir)) fs.mkdirSync(apksDir, { recursive: true });

app.use(express.json());
// Dòng code đúng để đọc thư mục public nằm bên ngoài file .exe
app.use(express.static(path.join(currentDir, 'public')));

// === CẤP QUYỀN CORS MẠNH NHẤT ĐỂ FILE HTML BÊN NGOÀI KẾT NỐI ĐƯỢC ===
app.use((req, res, next) => {
    res.header("Access-Control-Allow-Origin", "*");
    res.header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS");
    res.header("Access-Control-Allow-Headers", "Origin, X-Requested-With, Content-Type, Accept");
    res.header("Access-Control-Allow-Private-Network", "true");
    if (req.method === 'OPTIONS') {
        return res.status(200).end();
    }
    next();
});
// ==========================================================

app.get('/api/check', (req, res) => {
    exec('adb devices', (error, stdout) => res.json(error ? { success: false, message: error.message } : { success: true, data: stdout }));
});

app.get('/api/disconnect-all', (req, res) => {
    exec('adb disconnect', (error, stdout) => {
        if (error) return res.status(500).json({ success: false, message: error.message });
        res.json({ success: true, message: stdout });
    });
});

app.post('/api/pair', (req, res) => {
    const { ip, port, code } = req.body;
    if (!ip || !port || !code) return res.status(400).json({ success: false, message: 'Thiếu thông tin!' });
    exec(`adb pair ${ip}:${port} ${code}`, (error, stdout) => res.json(error ? { success: false, message: error.message } : { success: true, message: stdout }));
});

app.post('/api/connect', (req, res) => {
    const { ip, port } = req.body;
    if (!ip || !port) return res.status(400).json({ success: false, message: 'Thiếu IP/Port' });
    exec(`adb connect ${ip}:${port}`, (error, stdout) => res.json(error ? { success: false, message: error.message } : { success: true, message: stdout }));
});

// API QUẢN LÝ APP (BẢN CHIA THƯ MỤC)
app.get('/api/library', (req, res) => {
    try {
        const result = {};
        const items = fs.readdirSync(apksDir, { withFileTypes: true });

        result["Thư mục gốc"] = [];

        for (const item of items) {
            if (item.isDirectory()) {
                const folderPath = path.join(apksDir, item.name);
                const files = fs.readdirSync(folderPath);
                result[item.name] = files.filter(f => f.endsWith('.apk') || f.endsWith('.xapk'));
            } else if (item.isFile() && (item.name.endsWith('.apk') || item.name.endsWith('.xapk'))) {
                result["Thư mục gốc"].push(item.name);
            }
        }

        if (result["Thư mục gốc"].length === 0) delete result["Thư mục gốc"];
        for (const key in result) {
            if (result[key].length === 0) delete result[key];
        }

        res.json({ success: true, data: result });
    } catch (err) {
        res.status(500).json({ success: false, message: 'Lỗi đọc thư mục: ' + err.message });
    }
});

app.post('/api/install-library', (req, res) => {
    const { folder, fileName } = req.body;
    const relativePath = folder === "Thư mục gốc" ? fileName : path.join(folder, fileName);
    const filePath = path.join(apksDir, relativePath);
    
    if (!fs.existsSync(filePath)) return res.status(404).json({ success: false, message: 'Không tìm thấy file!' });
    
    installAppFile(filePath, fileName, false, res);
});

app.post('/api/install-apk', upload.single('apkFile'), (req, res) => {
    if (!req.file) return res.status(400).json({ success: false, message: 'Chưa có file!' });
    installAppFile(req.file.path, req.file.originalname, true, res);
});

function installAppFile(filePath, originalName, isUpload, res) {
    const ext = path.extname(originalName).toLowerCase();
    
    if (ext === '.xapk' || ext === '.zip') {
        const tempDir = filePath + '_extracted';
        try {
            const zipPath = filePath + '.zip';
            if (fs.existsSync(filePath)) {
                fs.copyFileSync(filePath, zipPath);
            }

            const zip = new AdmZip(zipPath);
            zip.extractAllTo(tempDir, true);
            if (fs.existsSync(zipPath)) fs.unlinkSync(zipPath);

            function findApks(dir) {
                let list = [];
                const files = fs.readdirSync(dir, { withFileTypes: true });
                for (const file of files) {
                    const fullPath = path.join(dir, file.name);
                    if (file.isDirectory()) {
                        list = list.concat(findApks(fullPath));
                    } else if (file.name.toLowerCase().endsWith('.apk')) {
                        list.push(fullPath);
                    }
                }
                return list;
            }

            const allApks = findApks(tempDir);

            if (allApks.length === 0) {
                if (fs.existsSync(tempDir)) fs.rmSync(tempDir, { recursive: true, force: true });
                if (isUpload && fs.existsSync(filePath)) fs.unlinkSync(filePath);
                return res.status(500).json({ success: false, message: 'Gói XAPK không chứa file APK nào!' });
            }

            // Sắp xếp tìm file APK chính (file nặng nhất chứa mã nguồn độc lập)
            allApks.sort((a, b) => fs.statSync(b).size - fs.statSync(a).size);
            const baseApk = allApks[0];

            console.log(`[+] Đang tiến hành cài đặt file chính: ${baseApk}`);

            // Thử cài đặt file APK chính độc lập trước
            exec(`adb install -r "${baseApk}"`, (error, stdout) => {
                if (error) {
                    // Nếu vẫn lỗi Missing Split, thử phương án gửi thông báo hướng dẫn người dùng
                    if (fs.existsSync(tempDir)) fs.rmSync(tempDir, { recursive: true, force: true });
                    if (isUpload && fs.existsSync(filePath)) fs.unlinkSync(filePath);
                    return res.status(500).json({ 
                        success: false, 
                        message: `Màn hình xe từ chối gói XAPK chia nhỏ này (Lỗi: Missing Split).\n👉 Khắc phục: Bạn hãy tải phiên bản ứng dụng dạng file .APK Universal (Đơn) thay vì dùng file .XAPK để cài đặt mượt mà 100%!` 
                    });
                }

                if (fs.existsSync(tempDir)) fs.rmSync(tempDir, { recursive: true, force: true });
                if (isUpload && fs.existsSync(filePath)) fs.unlinkSync(filePath);
                res.json({ success: true, message: `Cài đặt ứng dụng thành công!\n${stdout}` });
            });

        } catch (err) {
            if (fs.existsSync(tempDir)) fs.rmSync(tempDir, { recursive: true, force: true });
            if (isUpload && fs.existsSync(filePath)) fs.unlinkSync(filePath);
            return res.status(500).json({ success: false, message: 'Lỗi xử lý file XAPK: ' + err.message });
        }
    } 
    else {
        let targetPath = filePath;
        if (isUpload) {
            targetPath = filePath + '.apk';
            fs.renameSync(filePath, targetPath);
        }
        exec(`adb install -r "${targetPath}"`, (error, stdout) => {
            if (isUpload && fs.existsSync(targetPath)) fs.unlinkSync(targetPath);
            if (error) return res.status(500).json({ success: false, message: error.message });
            res.json({ success: true, message: `Cài đặt \({originalName} thành công!\n\){stdout}` });
        });
    }
}

function cleanupXapk(tempDir, originalFile, isUpload) {
    if (fs.existsSync(tempDir)) fs.rmSync(tempDir, { recursive: true, force: true });
    // Nếu bạn muốn GIỮ LẠI file gốc sau khi cài đặt (không bị xóa), hãy thêm dấu // vào trước dòng dưới đây:
    // if (isUpload && fs.existsSync(originalFile)) fs.unlinkSync(originalFile);
}

app.listen(port, () => {
    console.log(`[+] GConnect Server da bat thanh cong!`);
    console.log(`[+] Dang tu dong khoi dong trinh duyet vao http://127.0.0.1:${port}...`);
    
    // Lệnh gọi trình duyệt mở thẳng vào địa chỉ localhost (giống hôm qua)
    exec(`start http://127.0.0.1:${port}`, (err) => {
        if (err) {
            console.log('[-] Khong the tu dong mo, vui long tu vao http://127.0.0.1:8341');
        }
    });
});