// middleware/cloudinaryUpload.js
const multer = require('multer');
const cloudinary = require('../utils/cloudinary');

const allowedMimeTypes = new Set(['image/jpeg', 'image/png', 'image/jpg']);

const parser = multer({
  storage: multer.memoryStorage(),
  limits: { fileSize: 5 * 1024 * 1024 },
  fileFilter: (req, file, cb) => {
    if (allowedMimeTypes.has(file.mimetype)) {
      cb(null, true);
    } else {
      cb(new Error('Only JPG and PNG images are allowed'));
    }
  }
});

parser.uploadToCloudinary = (buffer, options = {}) =>
  new Promise((resolve, reject) => {
    const uploadStream = cloudinary.uploader.upload_stream(
      {
        folder: 'profile_pics',
        transformation: [{ width: 300, height: 300, crop: 'limit' }],
        ...options
      },
      (error, result) => {
        if (error) return reject(error);
        resolve(result);
      }
    );
    uploadStream.end(buffer);
  });

module.exports = parser;
