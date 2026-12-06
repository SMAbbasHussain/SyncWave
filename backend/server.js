const express = require('express');
const mongoose = require('mongoose');
const dotenv = require('dotenv');
const cors = require('cors');
const session = require('express-session');
const passport = require('passport');
const helmet = require('helmet');
const rateLimit = require('express-rate-limit');
const mongoSanitize = require('express-mongo-sanitize');
const { createServer } = require('http');
const { Server } = require('socket.io');
const jwt = require('jsonwebtoken');
const User = require('./models/User');
const AnonymousGroup = require('./models/AnonymousGroup');
const Chat = require('./models/Chat');



const aiRoutes = require('./routes/aiRoutes');
const authRoutes = require('./routes/authRoutes');
const userRoutes = require('./routes/userRoutes');
const groupRoutes = require('./routes/groupRoutes');
const chatRoutes = require('./routes/chatRoutes');
const friendRoutes = require('./routes/friendRoutes');
const groupMessageRoutes = require('./routes/groupMessageRoutes');
const anonymousGroupRoutes = require('./routes/anonymousGroupRoutes');
const notificationRoutes = require('./routes/notificationRoutes');
const { initializeSocket } = require('./services/socket');
require('./services/passport');

// Load environment variables
dotenv.config({ path: './.env' });

// Initialize Express app
const app = express();
const httpServer = createServer(app);

// Enhanced security middleware
app.use(helmet());
app.use((req, res, next) => {
  if (req.body && typeof req.body === 'object') {
    mongoSanitize.sanitize(req.body);
  }
  if (req.params && typeof req.params === 'object') {
    mongoSanitize.sanitize(req.params);
  }
  if (req.query && typeof req.query === 'object') {
    mongoSanitize.sanitize(req.query);
  }
  next();
});
app.use(cors({
  origin: process.env.CLIENT_URLS ? process.env.CLIENT_URLS.split(',') : 'http://localhost:3000',
  credentials: true,
  methods: ['GET', 'POST', 'PUT', 'DELETE', 'OPTIONS']
}));

app.set('trust proxy', 1);

// Rate limiting
const apiLimiter = rateLimit({
  windowMs: 15 * 60 * 1000, // 15 minutes
  max: 1000,
  message: 'Too many requests from this IP, please try again later',
  standardHeaders: true,
  legacyHeaders: false
});

app.use('/api/', apiLimiter);

// Body parsing - Increased limit for base64 images
app.use(express.json({ limit: '10mb' }));
app.use(express.urlencoded({ extended: true, limit: '10mb' }));

// Session configuration for OAuth
const sessionMiddleware = session({
  secret: process.env.SESSION_SECRET || 'supersecretkey',
  resave: false,
  saveUninitialized: false,
  cookie: {
    maxAge: 24 * 60 * 60 * 1000, // 1 day
    secure: process.env.NODE_ENV === 'production',
    httpOnly: true,
    sameSite: process.env.NODE_ENV === 'production' ? 'none' : 'lax'
  },
  // In production, you must use a session store like connect-mongo
  // For now, checking if connect-mongo is available.
  store: mongoose.connection.readyState === 1 ? require('connect-mongo').create({
    mongoUrl: process.env.MONGODB_URI,
    ttl: 24 * 60 * 60, // 1 day
    collectionName: 'sessions'
  }) : null
});

app.use(sessionMiddleware);

// Initialize Passport
app.use(passport.initialize());
app.use(passport.session());

// Initialize Socket.IO with better configuration
const io = new Server(httpServer, {
  cors: {
    origin: process.env.CLIENT_URLS ? process.env.CLIENT_URLS.split(',') : 'http://localhost:3000',
    methods: ['GET', 'POST'],
    credentials: true
  },
  transports: ['websocket', 'polling'],
  connectionStateRecovery: {
    maxDisconnectionDuration: 2 * 60 * 1000,
    skipMiddlewares: true
  }
});

// Database connection with retry logic
const connectWithRetry = () => {
  mongoose.connect(process.env.MONGODB_URI, {
    autoIndex: process.env.NODE_ENV !== 'production'
  })
  .then(() => console.log('✅ Connected to MongoDB'))
  .catch(err => {
    console.error('❌ MongoDB connection error:', err);
    setTimeout(connectWithRetry, 5000);
  });
};

connectWithRetry();

app.use((req, res, next) => {
  req.io = io;
  next();
});

// API Routes
app.use('/api/auth', authRoutes);
app.use('/api/users', userRoutes);
app.use('/api/groups', groupRoutes);
app.use('/api/chat', chatRoutes);
app.use('/api/group-messages', groupMessageRoutes);
app.use('/api/ai', aiRoutes);
app.use('/api/friends', friendRoutes);
app.use('/api/anonymous-groups', anonymousGroupRoutes);
app.use('/api/notifications', notificationRoutes);

// Health check endpoint
app.get('/api/health', (req, res) => {
  res.status(200).json({ status: 'OK', timestamp: new Date() });
});

// 404 handler
app.use((req, res) => {
  res.status(404).json({ error: 'Not Found' });
});

// Error handling middleware
app.use((err, req, res, next) => {
  console.error(err.stack);
  const statusCode = err.statusCode || 500;
  res.status(statusCode).json({ error: 'Internal Server Error' });
});

// JWT verification function
const verifyJWT = async (token) => {
  try {
    if (!token) throw new Error('No token provided');
    const cleanToken = token.startsWith('Bearer ') ? token.slice(7) : token;
    const decoded = jwt.verify(cleanToken, process.env.JWT_SECRET);
    const user = await User.findById(decoded.userId || decoded.id).select('-password');
    if (!user) throw new Error('User not found');
    return user;
  } catch (error) {
    console.error('JWT verification error:', error.message);
    throw new Error('Invalid token');
  }
};

// Socket.IO authentication middleware
io.use(async (socket, next) => {
  try {
    const token = socket.handshake.auth.token;
    if (!token) {
      return next(new Error('No token provided'));
    }
    const user = await verifyJWT(token);
    socket.user = user;
    socket.userId = user._id.toString();
    next();
  } catch (err) {
    console.error('Socket authentication error:', err.message);
    next(new Error(`Authentication failed: ${err.message}`));
  }
});

// <<< NEW: Map to track which anonymous group a socket is in. Key: socket.id, Value: groupId >>>
const socketToAnonymousGroupMap = new Map();

// Connection event handler
io.on('connection', async (socket) => {
  console.log(`✅ User connected: ${socket.user.username} (${socket.id})`);

  socket.join(socket.userId);
  console.log(`   > User ${socket.userId} joined their personal room.`);

  const userChats = await Chat.find({ participants: socket.userId, isActive: true });
  userChats.forEach(chat => {
      const chatId = chat._id.toString();
      socket.join(chatId);
      console.log(`   > User ${socket.userId} joined chat room: ${chatId}`);
    });
  
  // <<< NEW: Reusable logic for leaving an anonymous group >>>
  const handleAnonymousGroupLeave = async () => {
    const groupId = socketToAnonymousGroupMap.get(socket.id);
    if (groupId) {
      try {
        socket.leave(groupId);
        socketToAnonymousGroupMap.delete(socket.id);

        // This is the safe way: decrement the count and get the NEW document back.
        const updatedGroup = await AnonymousGroup.findByIdAndUpdate(
          groupId,
          { $inc: { activeMembersCount: -1 } },
          { new: true } // This option is VITAL. It returns the document *after* the update.
        );

        // If the group was deleted by another process while we were working, exit gracefully.
        if (!updatedGroup) {
            console.log(`   > Group ${groupId} was already deleted.`);
            // Also emit a delete event in case clients missed it.
            io.emit('groupDeleted', { groupId });
            return;
        }
        
        console.log(`   > User ${socket.user.username} left group ${groupId}. New count: ${updatedGroup.activeMembersCount}`);
        io.to(groupId).emit('userLeft', { userId: socket.userId, username: socket.user.username });

        // **** ROBUST DELETION CHECK ****
        // This block will now only run if the group's member count is 0 OR LESS
        // AND the isTemporary flag is explicitly true.
        // Because of our fix in createGroup, user-created groups will have isTemporary: false,
        // so this block will NOT run for them.
        if (updatedGroup.activeMembersCount <= 0 && updatedGroup.isTemporary) {
          await AnonymousGroup.findByIdAndDelete(groupId);
          console.log(`   > Deleted empty temporary group: ${groupId}`);
          // Let all clients know this group is gone so they can remove it from their lists.
          io.emit('groupDeleted', { groupId });
        }
      } catch (error) {
        console.error(`Error handling leave for group ${groupId}:`, error);
      }
    }
  };

  // <<< NEW: Listener for joining an anonymous group >>>
  socket.on('joinAnonymousGroup', async (groupId) => {
    try {
      socket.join(groupId);
      socketToAnonymousGroupMap.set(socket.id, groupId);

      await AnonymousGroup.findByIdAndUpdate(groupId, { $inc: { activeMembersCount: 1 } });
      
      console.log(`   > User ${socket.user.username} joined anonymous group ${groupId}`);
      io.to(groupId).emit('userJoined', { userId: socket.userId, username: socket.user.username });
    } catch (error) {
      console.error(`Error joining anonymous group ${groupId}:`, error);
      socket.emit('error', 'Could not join the anonymous group.');
    }
  });

  // <<< NEW: Listener for explicitly leaving an anonymous group >>>
  socket.on('leaveAnonymousGroup', async () => {
    await handleAnonymousGroupLeave();
  });
  
  // <<< UPDATED: Disconnect logic >>>
  socket.on('disconnect', (reason) => {
    console.log(`❌ User disconnected: ${socket.user.username} - Reason: ${reason}`);
    // Trigger the same leave logic when a user disconnects
    handleAnonymousGroupLeave();
  });

  socket.on('error', (error) => {
    console.error(`Socket error for user ${socket.user.username}:`, error);
  });
});

// Initialize Socket.IO handlers from other services if any
initializeSocket(io);

// Start server
const PORT = process.env.PORT || 5000;
httpServer.listen(PORT, () => {
  console.log(`🚀 Server running on port ${PORT}`);
});

process.on('unhandledRejection', (err) => console.error('Unhandled Rejection:', err));
process.on('uncaughtException', (err) => {
  console.error('Uncaught Exception:', err);
  process.exit(1);
});
